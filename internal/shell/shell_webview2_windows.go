//go:build windows

package shell

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"aria-ng-desktop/internal/bridge"
	"aria-ng-desktop/internal/logger"

	"github.com/zzl/go-com/com"
	"github.com/zzl/go-webview2/wv2"
	"github.com/zzl/go-win32api/v2/win32"
)

// 托盘回调消息与菜单项命令 ID（自定义 WM_APP 区间，避免与窗口消息冲突）。
const (
	trayCallbackMsg = win32.WM_APP + 1
	trayCmdShow     = 1
	trayCmdExit     = 2
	// 托盘图标在 PE 资源中的组图标 ID（resource_windows_amd64.syso，RT_GROUP_ICON=1）。
	trayIconResID = 1
	// 窗口类名，单实例激活已有窗口时 FindWindowW 据此定位。
	classWindowName = "AriaNgDesktop"
)

// 窗口全局状态（消息过程与 WebView2 回调共享）。
var (
	gHwnd       win32.HWND
	gController *wv2.ICoreWebView2Controller
	gWebview    *wv2.ICoreWebView2
	gScope      *com.Scope
	gBridge     *bridge.Bridge

	gTrayAdded bool
	gTrayIcon  win32.HICON
)

type webview2App struct {
	width, height int
}

func newPlatform(width, height int) App {
	return &webview2App{width: width, height: height}
}

func (a *webview2App) Run(fe Frontend, b *bridge.Bridge) error {
	gBridge = b

	com.Initialize()
	gScope = com.NewScope()
	defer gScope.Leave()

	// 预加载 WebView2Loader.dll：lazy DLL 按名加载，须先按绝对路径 LoadLibrary。
	preloadLoaderDll()
	wv2.EnsureRuntimeAvailable()

	hInst, _ := win32.GetModuleHandleW(nil)

	hCursor, _ := win32.LoadCursorW(0, win32.IDC_ARROW)
	// 从 exe 资源加载自定义图标，作为窗口类大/小图标；否则标题栏与任务栏
	// 会回退到系统通用空白图标。
	hIcon, _ := win32.LoadIconW(hInst, win32.MAKEINTRESOURCE(trayIconResID))
	gTrayIcon = hIcon
	wcex := win32.WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(win32.WNDCLASSEXW{})),
		Style:         win32.CS_HREDRAW | win32.CS_VREDRAW,
		LpfnWndProc:   syscall.NewCallback(wndProc),
		HInstance:     hInst,
		HIcon:         hIcon,
		HIconSm:       hIcon,
		HCursor:       hCursor,
		HbrBackground: win32.HBRUSH(win32.COLOR_WINDOW + 1),
		LpszClassName: win32.StrToPwstr(classWindowName),
	}

	if ret, _ := win32.RegisterClassExW(&wcex); ret == 0 {
		return fmt.Errorf("RegisterClassExW 失败")
	}

	// DPI 补偿：先按 96 DPI 定逻辑尺寸，再按系统 DPI 换算物理尺寸。
	dpi := win32.GetDpiForSystem()
	scale := float64(dpi) / 96.0
	physW := int32(float64(a.width) * scale)
	physH := int32(float64(a.height) * scale)
	if sw, _ := win32.GetSystemMetrics(0); sw > 0 && physW > sw {
		physW = sw
	}
	if sh, _ := win32.GetSystemMetrics(1); sh > 0 && physH > sh {
		physH = sh
	}

	hWnd, _ := win32.CreateWindowExW(
		0,
		win32.StrToPwstr(classWindowName),
		win32.StrToPwstr("AriaNg Desktop"),
		win32.WS_OVERLAPPEDWINDOW,
		win32.CW_USEDEFAULT, win32.CW_USEDEFAULT,
		physW, physH,
		0, 0, hInst, nil,
	)
	if hWnd == 0 {
		return fmt.Errorf("CreateWindowExW 失败")
	}
	gHwnd = hWnd
	// 显式投递大/小图标到窗口，确保标题栏与任务栏都使用自定义图标。
	if gTrayIcon != 0 {
		win32.SendMessageW(hWnd, win32.WM_SETICON, win32.WPARAM(win32.ICON_BIG), win32.LPARAM(gTrayIcon))
		win32.SendMessageW(hWnd, win32.WM_SETICON, win32.WPARAM(win32.ICON_SMALL), win32.LPARAM(gTrayIcon))
	}
	win32.ShowWindow(hWnd, win32.SW_SHOW)
	win32.UpdateWindow(hWnd)
	addTrayIcon(hInst)

	// 注入桥事件推送回调：业务事件 -> 前端。
	b.Emitter = func(event string, payload any) {
		if gWebview == nil {
			return
		}
		msg := map[string]any{"type": "event", "event": event, "payload": payload}
		if data, err := json.Marshal(msg); err == nil {
			gWebview.PostWebMessageAsJson(string(data))
		}
	}

	// 用户数据目录便携化：显式锚定 exe 同级 data/webview2，避免落到系统默认位置。
	if fe.Wv2DataDir != "" {
		_ = os.MkdirAll(fe.Wv2DataDir, 0o755)
	}

	wv2.CreateCoreWebView2EnvironmentWithOptions("", fe.Wv2DataDir, nil,
		wv2.NewICoreWebView2CreateCoreWebView2EnvironmentCompletedHandlerByFunc(
			func(errorCode com.Error, env *wv2.ICoreWebView2Environment) com.Error {
				env.CreateCoreWebView2Controller(hWnd,
					wv2.NewICoreWebView2CreateCoreWebView2ControllerCompletedHandlerByFunc(
						func(errorCode com.Error, controller *wv2.ICoreWebView2Controller) com.Error {
							defer com.NewScope().Leave()
							if controller != nil {
								gController = controller
								gScope.AddComPtr(gController, true)
								gController.GetCoreWebView2(&gWebview)
								gScope.AddComPtr(gWebview, true)
							}

							var settings *wv2.ICoreWebView2Settings
							gWebview.GetSettings(&settings)
							settings.SetIsScriptEnabled(win32.TRUE)
							settings.SetIsWebMessageEnabled(win32.TRUE)

							var bounds wv2.TagRECT
							win32.GetClientRect(hWnd, (*win32.RECT)(&bounds))
							gController.SetBounds(bounds)

							// 文档创建脚本：先装桥，再收集前端错误，最后注入默认 RPC 配置。
							gWebview.AddScriptToExecuteOnDocumentCreated(bridgeScript, nil)
							gWebview.AddScriptToExecuteOnDocumentCreated(corePanelScript, nil)
							gWebview.AddScriptToExecuteOnDocumentCreated(capabilityPolicyScript, nil)
							gWebview.AddScriptToExecuteOnDocumentCreated(errorCollectorScript, nil)
							gWebview.AddScriptToExecuteOnDocumentCreated(diagProbeScript, nil)
							if os.Getenv("ARIA_NG_NO_RPC") == "" {
								gWebview.AddScriptToExecuteOnDocumentCreated(rpcConfigScript(fe.RPC), nil)
							}

							// 前端 -> 外壳消息。
							gWebview.Add_WebMessageReceived(
								wv2.NewICoreWebView2WebMessageReceivedEventHandlerByFunc(
									func(webview *wv2.ICoreWebView2, args *wv2.ICoreWebView2WebMessageReceivedEventArgs) com.Error {
										handleWebMessage(webview, args)
										return com.Error(win32.S_OK)
									}, true), nil)

							// 首帧导航完成后回读前端收集到的错误，便于真机定位。
							gWebview.Add_NavigationCompleted(
								wv2.NewICoreWebView2NavigationCompletedEventHandlerByFunc(
									func(sender *wv2.ICoreWebView2, args *wv2.ICoreWebView2NavigationCompletedEventArgs) com.Error {
										gWebview.ExecuteScript(diagReadScript,
										wv2.NewICoreWebView2ExecuteScriptCompletedHandlerByFunc(
											func(err com.Error, result string) com.Error {
												if result != "" {
													fmt.Println("[webview diag]", result)
												}
											return com.Error(win32.S_OK)
											}, true))
										return com.Error(win32.S_OK)
									}, true), nil)

							// 加载前端：优先壳内 HTTP 静态服务，回退本地 file://。
							gWebview.Navigate(frontendURL(fe))
							return com.Error(win32.S_OK)
						}, true))
				return com.Error(win32.S_OK)
			}, true))

	// 消息循环。
	var msg win32.MSG
	for {
		ret, _ := win32.GetMessageW(&msg, 0, 0, 0)
		if ret == 0 {
			break
		}
		win32.TranslateMessage(&msg)
		win32.DispatchMessageW(&msg)
	}
	return nil
}

// handleWebMessage 解析前端桥请求并路由到业务层。
func handleWebMessage(_ *wv2.ICoreWebView2, args *wv2.ICoreWebView2WebMessageReceivedEventArgs) {
	var raw win32.PWSTR
	if err := args.GetWebMessageAsJson(&raw); err != 0 {
		return
	}
	defer win32.CoTaskMemFree(unsafe.Pointer(raw))

	var req struct {
		ID     int             `json:"id"`
		Method string          `json:"method"`
		Req    json.RawMessage `json:"req"`
	}
	if err := json.Unmarshal([]byte(win32.PwstrToStr(raw)), &req); err != nil {
		return
	}

	result, err := gBridge.Dispatch(context.Background(), req.Method, req.Req)
	resp := map[string]any{"id": req.ID}
	if err != nil {
		resp["ok"] = false
		resp["error"] = err.Error()
	} else {
		resp["ok"] = true
		resp["result"] = result
	}
	if data, mErr := json.Marshal(resp); mErr == nil && gWebview != nil {
		gWebview.PostWebMessageAsJson(string(data))
	}
}

// wndProc 处理窗口消息：尺寸同步、托盘交互与退出。
func wndProc(hWnd win32.HWND, message uint32, wParam win32.WPARAM, lParam win32.LPARAM) win32.LRESULT {
	switch message {
	case win32.WM_SIZE:
		if gController != nil {
			var bounds wv2.TagRECT
			win32.GetClientRect(hWnd, (*win32.RECT)(&bounds))
			gController.SetBounds(bounds)
		}
	case win32.WM_SHOWWINDOW:
		// 隐藏到托盘后重新可见（托盘双击/菜单/第二实例激活）时，WebView2 表面
		// 可能已不随 WM_SIZE 重绘，这里恢复可见状态并重设边界，避免白屏。
		if wParam != 0 && gController != nil {
			_ = gController.SetIsVisible(1)
			var bounds wv2.TagRECT
			win32.GetClientRect(hWnd, (*win32.RECT)(&bounds))
			gController.SetBounds(bounds)
		}
	case win32.WM_CLOSE:
		// 点标题栏关闭按钮不退出，改为隐藏到系统托盘；真正退出走托盘菜单「退出」。
		// 隐藏期间让 WebView2 释放可见表面，避免恢复时白屏。
		if gController != nil {
			_ = gController.SetIsVisible(0)
		}
		win32.ShowWindow(hWnd, win32.SW_HIDE)
		return 0
	case trayCallbackMsg:
		// 托盘鼠标消息：lParam 低字为具体鼠标事件。
		switch uint32(lParam & 0xffff) {
		case win32.WM_RBUTTONUP:
			showTrayMenu(hWnd)
		case win32.WM_LBUTTONDBLCLK:
			showMainWindow(hWnd)
		}
	case wmActivateMain:
		// 第二实例投递：由本进程恢复并前置主窗口（走同进程 showMainWindow，不受前台锁限制）。
		showMainWindow(hWnd)
	case win32.WM_COMMAND:
		switch uint16(wParam) {
		case trayCmdShow:
			showMainWindow(hWnd)
		case trayCmdExit:
			win32.DestroyWindow(hWnd)
		}
	case win32.WM_DESTROY:
		removeTrayIcon()
		win32.PostQuitMessage(0)
	default:
		return win32.DefWindowProcW(hWnd, message, wParam, lParam)
	}
	return 0
}

// addTrayIcon 向通知区域注册托盘图标。
func addTrayIcon(hInst win32.HINSTANCE) {
	var nid win32.NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = gHwnd
	nid.UID = 1
	nid.UFlags = win32.NIF_MESSAGE | win32.NIF_ICON | win32.NIF_TIP
	nid.UCallbackMessage = trayCallbackMsg
	nid.HIcon = gTrayIcon
	tip, _ := syscall.UTF16FromString("AriaNg Desktop")
	copy(nid.SzTip[:], tip)
	if win32.Shell_NotifyIconW(win32.NIM_ADD, &nid) != 0 {
		gTrayAdded = true
		logger.App().Printf("托盘图标已注册")
	} else {
		logger.App().Printf("托盘图标注册失败")
	}
}

// removeTrayIcon 从通知区域移除托盘图标（退出时调用）。
func removeTrayIcon() {
	if !gTrayAdded {
		return
	}
	var nid win32.NOTIFYICONDATAW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = gHwnd
	nid.UID = 1
	win32.Shell_NotifyIconW(win32.NIM_DELETE, &nid)
	gTrayAdded = false
}

// showMainWindow 恢复并前置主窗口；隐藏期间不触发 WM_SIZE，恢复后需重设 WebView2
// 可见状态与边界，避免控件仍按旧表面裁剪而出现白屏。
func showMainWindow(hWnd win32.HWND) {
	win32.ShowWindow(hWnd, win32.SW_RESTORE)
	win32.SetForegroundWindow(hWnd)
	if gController != nil {
		_ = gController.SetIsVisible(1)
		var bounds wv2.TagRECT
		win32.GetClientRect(hWnd, (*win32.RECT)(&bounds))
		gController.SetBounds(bounds)
	}
}

// showTrayMenu 弹出托盘右键菜单；选择项经 WM_COMMAND 回传 wndProc。
func showTrayMenu(hWnd win32.HWND) {
	menu, _ := win32.CreatePopupMenu()
	win32.AppendMenuW(menu, win32.MF_STRING, trayCmdShow, win32.StrToPwstr("显示主窗口"))
	win32.AppendMenuW(menu, win32.MF_STRING, trayCmdExit, win32.StrToPwstr("退出"))

	var pt win32.POINT
	win32.GetCursorPos(&pt)
	// 必须先前置窗口，否则弹出菜单收到选择后不会自动关闭。
	win32.SetForegroundWindow(hWnd)
	win32.TrackPopupMenu(menu, win32.TPM_RIGHTBUTTON, pt.X, pt.Y, 0, hWnd, nil)
	win32.DestroyMenu(menu)
}

// frontendURL 按是否提供壳内静态服务地址，返回 HTTP 或 file:// 入口 URL。
// HTTP 入口直接带上默认 hash 路由，避免空 hash 下 ngRoute 初始重定向未激活。
func frontendURL(fe Frontend) string {
	if fe.BaseURL != "" {
		return strings.TrimRight(fe.BaseURL, "/") + "/" + fe.Entry + "#!/downloading"
	}
	return localFileURL(fe.DistDir, fe.Entry)
}

// localFileURL 把本地目录 + 入口文件转成 file:/// 绝对 URL。
func localFileURL(distDir, entry string) string {
	abs := filepath.Join(distDir, entry)
	if absPath, err := filepath.Abs(abs); err == nil {
		abs = absPath
	}
	return "file:///" + filepath.ToSlash(abs)
}

// preloadLoaderDll 在 exe 同目录（含 x64 子目录）查找并预加载 Loader。
func preloadLoaderDll() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	dir := filepath.Dir(exe)
	for _, name := range []string{"WebView2Loader.dll", filepath.Join("x64", "WebView2Loader.dll")} {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			win32.LoadLibraryW(win32.StrToPwstr(p))
			return
		}
	}
}
