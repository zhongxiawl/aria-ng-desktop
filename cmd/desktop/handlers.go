package main

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"aria-ng-desktop/internal/bridge"
	"aria-ng-desktop/internal/config"
	"aria-ng-desktop/internal/core"
	"aria-ng-desktop/internal/logger"
)

// tagVersionRe 从 release 标签提取纯语义版本号段（兼容 v1.2.3、release-1.37.0）。
var tagVersionRe = regexp.MustCompile(`\d+\.\d+(?:\.\d+)*`)

// tagVersion 归一化 release 标签：去除 v / release- 等前缀，返回数字版本号。
func tagVersion(tag string) string {
	if m := tagVersionRe.FindString(tag); m != "" {
		return m
	}
	return strings.TrimPrefix(tag, "v")
}

// registerHandlers 把前端可调用方法挂到消息桥。
func registerHandlers(b *bridge.Bridge, mgr *core.Manager, cfg *config.Config) {
	dl := mgr.Downloader()

	// core.status 返回当前内核实例状态与连接信息。
	b.Register("core.status", func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		inst := mgr.Snapshot()
		if inst == nil {
			return json.Marshal(map[string]any{"status": core.StatusStopped})
		}
		caps := make([]string, 0, len(inst.Spec.Capabilities))
		for _, c := range inst.Spec.Capabilities {
			caps = append(caps, string(c))
		}
		return json.Marshal(map[string]any{
			"id":            string(inst.Spec.ID),
			"name":          inst.Spec.DisplayName,
			"status":        string(inst.Status),
			"endpoint":      inst.Endpoint,
			"version":       inst.Version,
			"capabilities":  caps,
			"methods":       inst.Methods,
			"notifications": inst.Notifications,
		})
	})

	// core.list 返回全部内核清单、就绪状态与能力集。
	b.Register("core.list", func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		type item struct {
			ID           string   `json:"id"`
			Name         string   `json:"name"`
			Description  string   `json:"description"`
			Capabilities []string `json:"capabilities"`
			Installed    bool     `json:"installed"`
			AutoDownload bool     `json:"autoDownload"`
			Selected     bool     `json:"selected"`
			Running      bool     `json:"running"`
		}

		list := make([]item, 0, len(core.Registry))
		inst := mgr.Snapshot()
		for i := range core.Registry {
			spec := &core.Registry[i]
			caps := make([]string, 0, len(spec.Capabilities))
			for _, c := range spec.Capabilities {
				caps = append(caps, string(c))
			}
			list = append(list, item{
				ID:           string(spec.ID),
				Name:         spec.DisplayName,
				Description:  spec.Description,
				Capabilities: caps,
				Installed:    dl.IsInstalled(cfg, spec),
				AutoDownload: spec.Repo != "",
				Selected:     cfg.SelectedCore == string(spec.ID),
				Running:      inst != nil && inst.Spec.ID == spec.ID,
			})
		}
		return json.Marshal(map[string]any{"cores": list})
	})

	// core.install 下载并就位指定内核。
	b.Register("core.install", func(ctx context.Context, req json.RawMessage) (json.RawMessage, error) {
		var in struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(req, &in); err != nil {
			return nil, err
		}
		spec, ok := core.Find(core.CoreID(in.ID))
		if !ok {
			return nil, fmt.Errorf("未知内核: %s", in.ID)
		}
		p, err := dl.Install(ctx, cfg, spec)
		if err != nil {
			logger.App().Printf("内核安装失败 %s: %v", in.ID, err)
			return nil, err
		}
		return json.Marshal(map[string]any{"ok": true, "path": p})
	})

	// core.switch 切换到指定内核并持久化选择。
	b.Register("core.switch", func(ctx context.Context, req json.RawMessage) (json.RawMessage, error) {
		var in struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(req, &in); err != nil {
			return nil, err
		}
		if err := mgr.Start(ctx, core.CoreID(in.ID)); err != nil {
			return nil, err
		}
		cfg.SelectedCore = in.ID
		if err := cfg.Save(); err != nil {
			// 内核已运行但选择未落盘：下次启动会回退到原配置，记日志并向前端报错可见。
			logger.App().Printf("切换内核后保存配置失败: %v", err)
			return nil, fmt.Errorf("内核已切换，但保存选择失败: %w", err)
		}
		return json.Marshal(map[string]any{"ok": true})
	})

	// core.capabilities 返回当前运行内核的能力集。
	b.Register("core.capabilities", func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		inst := mgr.Snapshot()
		caps := []string{}
		if inst != nil {
			for _, c := range inst.Spec.Capabilities {
				caps = append(caps, string(c))
			}
		}
		return json.Marshal(map[string]any{"capabilities": caps})
	})

	// core.updates 返回各内核当前版本、上游最新版本与是否可更新。
	// 上游查询失败不阻断：latestTag 置空，前端按“未知”处理。
	b.Register("core.updates", func(ctx context.Context, _ json.RawMessage) (json.RawMessage, error) {
		type item struct {
			ID             string   `json:"id"`
			Name           string   `json:"name"`
			Description  string   `json:"description"`
			Capabilities   []string `json:"capabilities"`
			Installed      bool     `json:"installed"`
			AutoDownload   bool     `json:"autoDownload"`
			Selected       bool     `json:"selected"`
			Running        bool     `json:"running"`
			CurrentVersion string   `json:"currentVersion"`
			LatestTag      string   `json:"latestTag"`
			UpdateAvailable bool    `json:"updateAvailable"`
		}

		list := make([]item, 0, len(core.Registry))
		inst := mgr.Snapshot()
		for i := range core.Registry {
			spec := &core.Registry[i]
			caps := make([]string, 0, len(spec.Capabilities))
			for _, c := range spec.Capabilities {
				caps = append(caps, string(c))
			}
			it := item{
				ID:             string(spec.ID),
				Name:           spec.DisplayName,
				Description:    spec.Description,
				Capabilities:   caps,
				Installed:      dl.IsInstalled(cfg, spec),
				AutoDownload:   spec.Repo != "",
				Selected:       cfg.SelectedCore == string(spec.ID),
				Running:        inst != nil && inst.Spec.ID == spec.ID,
				CurrentVersion: mgr.LocalVersion(spec),
			}
			if it.AutoDownload {
				if tag, err := dl.LatestTag(ctx, spec); err == nil {
					it.LatestTag = tagVersion(tag)
					it.UpdateAvailable = it.CurrentVersion != "" && it.LatestTag != "" &&
						tagVersion(it.LatestTag) != tagVersion(it.CurrentVersion)
				} else {
					logger.App().Printf("查询最新版本失败 %s: %v", spec.ID, err)
				}
			}
			list = append(list, it)
		}
		return json.Marshal(map[string]any{"cores": list})
	})

	// core.update 手动把指定内核更新到上游最新 release。
	// 若正在运行，先优雅停止以释放二进制占用，更新后重新拉起并回切。
	b.Register("core.update", func(ctx context.Context, req json.RawMessage) (json.RawMessage, error) {
		var in struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(req, &in); err != nil {
			return nil, err
		}
		spec, ok := core.Find(core.CoreID(in.ID))
		if !ok {
			return nil, fmt.Errorf("未知内核: %s", in.ID)
		}
		running := mgr.Snapshot() != nil && mgr.Snapshot().Spec.ID == spec.ID
		if running {
			_ = mgr.Stop(5 * time.Second)
		}
		newTag, err := dl.Update(ctx, cfg, spec)
		if err != nil {
			logger.App().Printf("内核更新失败 %s: %v", in.ID, err)
			// 二进制被占用或下载失败：若原实例已停，尝试回拉，避免留下空状态。
			if running {
				_ = mgr.Start(ctx, spec.ID)
			}
			return nil, err
		}
		if running {
			_ = mgr.Start(ctx, spec.ID)
		}
		return json.Marshal(map[string]any{"ok": true, "tag": tagVersion(newTag)})
	})

	// config.get 返回当前配置；本机回环场景下透出 RPC 地址与明文密钥，
	// 供外部浏览器扩展/脚本填写；theme 为界面主题。
	b.Register("config.get", func(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
		endpoint := fmt.Sprintf("http://127.0.0.1:%d/jsonrpc", cfg.RpcPort)
		if inst := mgr.Snapshot(); inst != nil && inst.Endpoint != "" {
			endpoint = inst.Endpoint
		}
		safe := map[string]any{
			"selectedCore": cfg.SelectedCore,
			"rpcPort":      cfg.RpcPort,
			"rpcEndpoint":  endpoint,
			"rpcSecret":    cfg.RpcSecret,
			"downloadDir":  cfg.DownloadDir,
			"coreBinaries": cfg.CoreBinaries,
			"theme":        cfg.Theme,
		}
		return json.Marshal(safe)
	})

	// config.setTheme 持久化界面主题：light / dark / system。
	b.Register("config.setTheme", func(_ context.Context, req json.RawMessage) (json.RawMessage, error) {
		var in struct {
			Theme string `json:"theme"`
		}
		if err := json.Unmarshal(req, &in); err != nil {
			return nil, err
		}
		switch in.Theme {
		case "light", "dark", "system":
		default:
			return nil, fmt.Errorf("未知主题: %s", in.Theme)
		}
		cfg.Theme = in.Theme
		if err := cfg.Save(); err != nil {
			return nil, err
		}
		return json.Marshal(map[string]any{"ok": true, "theme": cfg.Theme})
	})

	// config.setSecret 切换 RPC 鉴权：noAuth 清空密钥（本机回环免鉴权），
	// regen 重新生成随机密钥；其余按传入 secret。密钥变化需重启内核生效。
	b.Register("config.setSecret", func(ctx context.Context, req json.RawMessage) (json.RawMessage, error) {
		var in struct {
			Secret string `json:"secret"`
			NoAuth bool   `json:"noAuth"`
			Regen  bool   `json:"regen"`
		}
		if err := json.Unmarshal(req, &in); err != nil {
			return nil, err
		}
		switch {
		case in.Regen:
			cfg.RpcSecret = config.GenerateSecret(16)
		case in.NoAuth:
			cfg.RpcSecret = ""
		default:
			cfg.RpcSecret = in.Secret
		}
		if err := cfg.Save(); err != nil {
			return nil, err
		}
		if err := mgr.Start(ctx, core.CoreID(cfg.SelectedCore)); err != nil {
			logger.App().Printf("切换密钥后重启内核失败: %v", err)
			return nil, fmt.Errorf("密钥已保存，但重启内核失败: %w", err)
		}
		return json.Marshal(map[string]any{"ok": true, "noAuth": cfg.RpcSecret == "", "secret": cfg.RpcSecret})
	})
}
