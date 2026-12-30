package core

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"aria-ng-desktop/internal/config"
)

// Downloader 负责从 GitHub Release 下载内核资产并就位到本地目录。
type Downloader struct {
	binDir      string
	hc          *http.Client
	githubToken string
}

// NewDownloader 创建下载器。binDir 为内置内核根目录。
// GitHub API 匿名访问受 60 次/小时限流；若环境变量 GITHUB_TOKEN 非空，
// 请求将携带 Bearer 凭据以解除匿名配额限制。
func NewDownloader(binDir string) *Downloader {
	return &Downloader{
		binDir:      binDir,
		hc:          &http.Client{Timeout: 120 * time.Second},
		githubToken: os.Getenv("GITHUB_TOKEN"),
	}
}

// InstallDir 返回某内核的安装目录（binDir/InstallSubDir）。
func (s *CoreSpec) InstallDir(binDir string) string {
	if s.InstallSubDir != "" {
		return filepath.Join(binDir, s.InstallSubDir)
	}
	return binDir
}

// ResolvePath 优先返回用户指定路径，其次安装目录下的二进制。
func (d *Downloader) ResolvePath(cfg *config.Config, spec *CoreSpec) string {
	if p := cfg.CoreBinaries[string(spec.ID)]; p != "" {
		return p
	}
	return filepath.Join(spec.InstallDir(d.binDir), spec.BinaryName)
}

// IsInstalled 判定二进制是否已就位。
func (d *Downloader) IsInstalled(cfg *config.Config, spec *CoreSpec) bool {
	p := d.ResolvePath(cfg, spec)
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// Install 下载并就位内核，返回二进制路径。已就位时直接返回。
func (d *Downloader) Install(ctx context.Context, cfg *config.Config, spec *CoreSpec) (string, error) {
	if spec.Repo == "" {
		return "", errors.New("该内核不支持自动下载，请在设置中手动指定二进制路径")
	}
	if d.IsInstalled(cfg, spec) {
		return d.ResolvePath(cfg, spec), nil
	}
	return d.downloadLatest(ctx, cfg, spec)
}

// Update 强制重新拉取最新 release 覆盖就位，返回最新版本标签。
// 与 Install 不同：即使已安装也重新下载，用于手动更新。
func (d *Downloader) Update(ctx context.Context, cfg *config.Config, spec *CoreSpec) (string, error) {
	if spec.Repo == "" {
		return "", errors.New("该内核不支持自动更新，请手动替换二进制")
	}
	rel, err := d.fetchRelease(ctx, spec)
	if err != nil {
		return "", err
	}
	asset, err := d.pickAssetFrom(rel, spec)
	if err != nil {
		return "", err
	}
	if _, err := d.downloadAsset(ctx, spec, asset); err != nil {
		return "", err
	}
	cfg.CoreBinaries[string(spec.ID)] = d.ResolvePath(cfg, spec)
	_ = cfg.Save()
	return rel.TagName, nil
}

// LatestTag 查询上游最新 release 标签；不支持自动下载的内核返回空串。
func (d *Downloader) LatestTag(ctx context.Context, spec *CoreSpec) (string, error) {
	if spec.Repo == "" {
		return "", nil
	}
	rel, err := d.fetchRelease(ctx, spec)
	if err != nil {
		return "", err
	}
	return rel.TagName, nil
}

// downloadLatest 下载并就位最新 release（不做已就位短路）。
func (d *Downloader) downloadLatest(ctx context.Context, cfg *config.Config, spec *CoreSpec) (string, error) {
	rel, err := d.fetchRelease(ctx, spec)
	if err != nil {
		return "", err
	}
	asset, err := d.pickAssetFrom(rel, spec)
	if err != nil {
		return "", err
	}
	p, err := d.downloadAsset(ctx, spec, asset)
	if err != nil {
		return "", err
	}
	cfg.CoreBinaries[string(spec.ID)] = p
	_ = cfg.Save()
	return p, nil
}

// downloadAsset 按归档类型把资产落盘到安装目录。
func (d *Downloader) downloadAsset(ctx context.Context, spec *CoreSpec, asset *releaseAsset) (string, error) {
	dstDir := spec.InstallDir(d.binDir)
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return "", err
	}
	var p string
	switch spec.Archive {
	case ArchiveExe:
		dst := filepath.Join(dstDir, spec.BinaryName)
		if err := d.downloadFile(ctx, asset.URL, dst); err != nil {
			return "", err
		}
		p = dst
	case ArchiveZip:
		if err := d.downloadAndUnzip(ctx, asset.URL, dstDir); err != nil {
			return "", err
		}
		// 部分官方包为一层版本目录嵌套二进制（如 aria2-<ver>-win-64bit-build1/aria2c.exe），
		// 递归查找目标可执行文件。
		p = findBinary(dstDir, spec.BinaryName)
	default:
		return "", fmt.Errorf("未知归档类型: %s", spec.Archive)
	}
	if p == "" {
		return "", fmt.Errorf("解压后未找到可执行文件 %s", spec.BinaryName)
	}
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("解压后未找到可执行文件 %s", spec.BinaryName)
	}
	return p, nil
}

// findBinary 在 root 下递归查找名为 name 的可执行文件，返回首个匹配的绝对路径；
// 未找到返回空串。
func findBinary(root, name string) string {
	var found string
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if filepath.Base(path) == name {
			found = path
			return filepath.SkipDir
		}
		return nil
	})
	return found
}

// githubRelease GitHub release API 响应（只取需要的字段）。
type githubRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

type releaseAsset struct {
	Name string
	URL  string
}

// fetchRelease 拉取 latest release 原始结构。
func (d *Downloader) fetchRelease(ctx context.Context, spec *CoreSpec) (*githubRelease, error) {
	apiURL := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", spec.Repo)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if d.githubToken != "" {
		req.Header.Set("Authorization", "Bearer "+d.githubToken)
	}

	resp, err := d.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
		return nil, fmt.Errorf("GitHub API 鉴权/限流（HTTP %d）：匿名额度已用尽，可设置 GITHUB_TOKEN 后重试", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("查询 release 失败: HTTP %d", resp.StatusCode)
	}

	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, err
	}
	return &rel, nil
}

// pickAsset 从 latest release 中按 AssetTags 选 Windows x64 资产。
func (d *Downloader) pickAsset(ctx context.Context, spec *CoreSpec) (*releaseAsset, error) {
	rel, err := d.fetchRelease(ctx, spec)
	if err != nil {
		return nil, err
	}
	return d.pickAssetFrom(rel, spec)
}

// pickAssetFrom 从给定 release 中按 AssetTags AND 匹配选资产。
func (d *Downloader) pickAssetFrom(rel *githubRelease, spec *CoreSpec) (*releaseAsset, error) {
	for i := range rel.Assets {
		if matchesAll(rel.Assets[i].Name, spec.AssetTags) {
			return &releaseAsset{Name: rel.Assets[i].Name, URL: rel.Assets[i].URL}, nil
		}
	}
	return nil, fmt.Errorf("release %s 未找到匹配资产 %v", rel.TagName, spec.AssetTags)
}

func matchesAll(name string, tags []string) bool {
	for _, t := range tags {
		if !strings.Contains(name, t) {
			return false
		}
	}
	return true
}

// versionRe 从 --version 输出首行提取语义版本号。
var versionRe = regexp.MustCompile(`\d+\.\d+(?:\.\d+)*`)

// BinaryVersion 执行二进制 --version 解析版本号；探测失败返回空串，不阻断。
func (d *Downloader) BinaryVersion(bin string) string {
	if bin == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--version")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	line := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
	if m := versionRe.FindString(line); m != "" {
		return m
	}
	return ""
}

// downloadFile 下载到目标文件（先写临时文件再 rename）。
func (d *Downloader) downloadFile(ctx context.Context, url, dst string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := d.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载失败: HTTP %d", resp.StatusCode)
	}

	tmp := dst + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// downloadAndUnzip 下载 zip 并解压到目标目录（防路径穿越）。
func (d *Downloader) downloadAndUnzip(ctx context.Context, url, dstDir string) error {
	tmp, err := os.CreateTemp("", "aria2-*.zip")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := d.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载失败: HTTP %d", resp.StatusCode)
	}
	if _, err := io.Copy(tmp, resp.Body); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()

	zr, err := zip.OpenReader(tmpName)
	if err != nil {
		return err
	}
	defer zr.Close()

	for _, f := range zr.File {
		rel := filepath.Clean(f.Name)
		if rel == ".." || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
			continue // 防路径穿越
		}
		target := filepath.Join(dstDir, rel)
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o755)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			rc.Close()
			return err
		}
		if _, err := io.Copy(out, rc); err != nil {
			out.Close()
			rc.Close()
			return err
		}
		out.Close()
		rc.Close()
	}
	return nil
}
