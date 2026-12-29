// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

package adapters

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/yatianxu/GameSeal/internal/config"
)

// BuiltinLib describes one statically linked permissive Go dependency (PRD §7).
type BuiltinLib struct {
	Module  string `json:"module"`
	License string `json:"license"`
	RoleZH  string `json:"role_zh"`
	RoleEN  string `json:"role_en"`
	Status  string `json:"status"` // always "active"
}

// ExternalWheelStatus describes detection and integration status of one PRD §7
// external orchestrated tool (Obfuz, GDMaim + Godot PCK AES, blind_watermark, Mist/Glaze).
type ExternalWheelStatus struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Category      string `json:"category"` // "code_obfuscation" | "watermark_provider" | "style_shield"
	License       string `json:"license"`
	Isolation     string `json:"isolation"` // "adapter" | "subprocess"
	Detected      bool   `json:"detected"`
	Active        bool   `json:"active"`
	SummaryZH     string `json:"summary_zh"`
	SummaryEN     string `json:"summary_en"`
	ProtectsZH    string `json:"protects_zh"`
	ProtectsEN    string `json:"protects_en"`
	SetupHintZH   string `json:"setup_hint_zh"`
	SetupHintEN   string `json:"setup_hint_en"`
	InstallCmd    string `json:"install_cmd,omitempty"`
	ConfigSnippet string `json:"config_snippet,omitempty"`
}

// PackagingGuide gives the developer concrete final-step encrypted packaging instructions.
type PackagingGuide struct {
	Engine       string   `json:"engine"`
	WrapCommand  string   `json:"wrap_command"`
	ChecklistZH  []string `json:"checklist_zh"`
	ChecklistEN  []string `json:"checklist_en"`
	HasBuildCmd  bool     `json:"has_build_cmd"`
	BuildCommand string   `json:"build_command,omitempty"`
}

// ToolchainReport is returned by `gameseal doctor` and `GET /api/v1/toolchain`.
type ToolchainReport struct {
	Engine           string                `json:"engine"`
	ActiveWMProvider string                `json:"active_wm_provider"`
	BuiltinLibraries []BuiltinLib          `json:"builtin_libraries"`
	ExternalWheels   []ExternalWheelStatus `json:"external_wheels"`
	Packaging        PackagingGuide        `json:"packaging"`
	NextActionZH     string                `json:"next_action_zh"`
	NextActionEN     string                `json:"next_action_en"`
}

// InspectToolchain checks built-in modules, external PRD §7 wheels, and
// generates tailored encrypted-packaging guidance for projectDir.
func InspectToolchain(ctx context.Context, projectDir string, cfg *config.Config) ToolchainReport {
	engine := "generic"
	activeProv := "builtin-dct"
	buildCmd := ""
	bwCmd := ""
	styleCmd := ""
	if cfg != nil {
		if cfg.Engine != "" {
			engine = cfg.Engine
		}
		if cfg.Watermark.Provider != "" {
			activeProv = cfg.Watermark.Provider
		}
		buildCmd = strings.TrimSpace(cfg.Build.Command)
		bwCmd = strings.TrimSpace(cfg.Providers.BlindWatermarkCmd)
		styleCmd = strings.TrimSpace(cfg.Providers.StyleShieldCmd)
	} else {
		if (UnityAdapter{}).Detect(projectDir) {
			engine = "unity"
		} else if (GodotAdapter{}).Detect(projectDir) {
			engine = "godot"
		}
	}

	builtins := []BuiltinLib{
		{Module: "golang.org/x/crypto", License: "BSD-3-Clause", RoleZH: "HKDF-SHA256 域隔离密钥派生与 ChaCha20 确定性流（零 CGo）", RoleEN: "HKDF-SHA256 domain key derivation & ChaCha20 stream (zero CGo)", Status: "active"},
		{Module: "golang.org/x/image", License: "BSD-3-Clause", RoleZH: "纯 Go PNG / JPEG / WebP 贴图编解码", RoleEN: "Pure-Go PNG / JPEG / WebP image codecs", Status: "active"},
		{Module: "gopkg.in/yaml.v3", License: "MIT / Apache-2.0", RoleZH: "gameseal.yaml 严格 Schema 解析与校验", RoleEN: "Strict gameseal.yaml schema parser & validator", Status: "active"},
		{Module: "github.com/spf13/cobra", License: "Apache-2.0", RoleZH: "标准化 CLI 子命令树与退出码契约", RoleEN: "Standard CLI command tree & layered exit codes", Status: "active"},
		{Module: "github.com/bmatcuk/doublestar/v4", License: "MIT", RoleZH: "跨平台 **/*.png 递归资产匹配与 .meta/.import 保护", RoleEN: "Cross-platform ** glob matcher with .meta/.import guards", Status: "active"},
		{Module: "github.com/mark3labs/mcp-go", License: "MIT", RoleZH: "只读审计型 stdio MCP Server（AI 助手安全接入）", RoleEN: "Read-only audit stdio MCP server for AI assistants", Status: "active"},
	}

	// 1. Obfuz (Unity)
	unityDetected := (UnityAdapter{}).Detect(projectDir)
	obfuzDetected := detectObfuz(projectDir)
	obfuz := ExternalWheelStatus{
		ID:            "obfuz",
		Name:          "Obfuz (Unity IL2CPP / Mono)",
		Category:      "code_obfuscation",
		License:       "MIT",
		Isolation:     "adapter",
		Detected:      obfuzDetected,
		Active:        unityDetected && obfuzDetected,
		ProtectsZH:    "废掉 dnSpy / Il2CppDumper 一键反编译，混淆 C# 符号、控制流与内存常量",
		ProtectsEN:    "Defeats dnSpy / Il2CppDumper with C# symbol obfuscation, control-flow flattening & memory encryption",
		SummaryZH:     boolText(obfuzDetected, "已在 Unity 工程中检测到 Obfuz 混淆包", "未在当前目录检测到 Obfuz（Unity 工程推荐接入）"),
		SummaryEN:     boolText(obfuzDetected, "Obfuz package detected in Unity project", "Obfuz not detected in current project (recommended for Unity)"),
		SetupHintZH:   "在 Unity Package Manager 通过 Git URL 安装 Obfuz，并将 Scripting Backend 切为 IL2CPP 后配合 gameseal wrap 打包。",
		SetupHintEN:   "Install Obfuz via Unity Package Manager (Git URL), set Scripting Backend to IL2CPP, then build with gameseal wrap.",
		InstallCmd:    "https://github.com/focus-creative-games/obfuz.git",
		ConfigSnippet: "Unity Player Settings:\n  Scripting Backend: IL2CPP\n  Managed Stripping Level: Medium+\n  Obfuz: Enable obfuscation on Assembly-CSharp",
	}

	// 2. GDMaim + Godot PCK AES-256
	godotDetected := (GodotAdapter{}).Detect(projectDir)
	gdmaimDetected := detectDir(filepath.Join(projectDir, "addons", "gdmaim"))
	pckEncrypted := detectGodotPCKEncrypt(projectDir)
	gdmaim := ExternalWheelStatus{
		ID:            "gdmaim",
		Name:          "GDMaim + Godot PCK AES-256",
		Category:      "code_obfuscation",
		License:       "MIT",
		Isolation:     "adapter",
		Detected:      gdmaimDetected || pckEncrypted,
		Active:        godotDetected && gdmaimDetected && pckEncrypted,
		ProtectsZH:    "阻断 GDRE Tools 秒级解包 .pck 场景/资源，并对导出 GDScript 做标识符与字符串混淆",
		ProtectsEN:    "Blocks GDRE Tools instant .pck unpacking via AES-256 encryption + GDScript obfuscation",
		SummaryZH:     fmt.Sprintf("GDMaim: %s · PCK AES 加密: %s", boolText(gdmaimDetected, "已安装", "未安装"), boolText(pckEncrypted, "已开启", "未开启")),
		SummaryEN:     fmt.Sprintf("GDMaim: %s · PCK AES: %s", boolText(gdmaimDetected, "installed", "missing"), boolText(pckEncrypted, "enabled", "disabled")),
		SetupHintZH:   "点击下方「生成 Godot 256-bit PCK 密钥」获取加密密钥并写入 export_presets.cfg，再启用 addons/gdmaim 插件。",
		SetupHintEN:   "Generate a 256-bit Godot PCK key below, enable encrypt_pck=true in export_presets.cfg, and install addons/gdmaim.",
		InstallCmd:    "https://github.com/cherriesandmochi/gdmaim",
		ConfigSnippet: "[preset.0]\nencrypt_pck=true\nencrypt_directory=true\n# Export template built with SCRIPT_AES256_ENCRYPTION_KEY=<64hex>",
	}

	// 3. blind_watermark (Python DWT-DCT-SVD subprocess)
	bwReady, bwDetail := detectBlindWatermark(ctx, bwCmd)
	bw := ExternalWheelStatus{
		ID:            "blind_watermark",
		Name:          "blind_watermark (DWT-DCT-SVD)",
		Category:      "watermark_provider",
		License:       "MIT",
		Isolation:     "subprocess",
		Detected:      bwReady,
		Active:        activeProv == "blind_watermark" && bwReady,
		ProtectsZH:    "可选极限抗旋转/大角度缩放频域水印增强后端（通过独立子进程调用，零污染 Go 二进制）",
		ProtectsEN:    "Optional DWT-DCT-SVD watermark provider for extreme rotation/scaling resilience (isolated subprocess)",
		SummaryZH:     boolText(bwReady, "Python blind_watermark 可用（"+bwDetail+"）", "未检测到 Python blind_watermark（当前使用内置纯 Go 8×8 DCT 引擎）"),
		SummaryEN:     boolText(bwReady, "Python blind_watermark ready ("+bwDetail+")", "Python blind_watermark not installed (using built-in pure-Go 8×8 DCT)"),
		SetupHintZH:   "安装 Python 包后，在 gameseal.yaml 设置 watermark.provider: blind_watermark 即可无缝切换。",
		SetupHintEN:   "Install the Python package, then set watermark.provider: blind_watermark in gameseal.yaml to switch.",
		InstallCmd:    "pip install blind-watermark",
		ConfigSnippet: "watermark:\n  provider: blind_watermark\nproviders:\n  blind_watermark_cmd: \"python3 scripts/providers/blind_watermark_bridge.py\"",
	}

	// 4. Mist / Glaze (Anti-AI Style Shield subprocess)
	styleReady := styleCmd != "" && detectCommandExecutable(styleCmd)
	style := ExternalWheelStatus{
		ID:            "style_shield",
		Name:          "Mist / Glaze (Style Shield)",
		Category:      "style_shield",
		License:       "Isolated Subprocess",
		Isolation:     "subprocess",
		Detected:      styleReady,
		Active:        styleReady,
		ProtectsZH:    "针对高价值立绘叠加视觉对抗扰动，干扰 AI LoRA 提取画风（独立子进程彻底隔离协议与私钥）",
		ProtectsEN:    "Applies adversarial style perturbation to key art against AI LoRA scraping (strict subprocess & license isolation)",
		SummaryZH:     boolText(styleReady, "已配置外部抗画风 CLI："+styleCmd, "未配置（按需配置本地 Mist / Glaze CLI 路径，绝不静态链接）"),
		SummaryEN:     boolText(styleReady, "Configured external CLI: "+styleCmd, "Not configured (optional; point to your local Mist/Glaze CLI wrapper)"),
		SetupHintZH:   "在 gameseal.yaml 的 providers.style_shield_cmd 填入本地 Mist/Glaze 包装脚本路径，GameSeal 会在剥离私钥后通过子进程调用。",
		SetupHintEN:   "Set providers.style_shield_cmd in gameseal.yaml; GameSeal invokes it as an isolated subprocess with SanitizedEnv.",
		ConfigSnippet: "providers:\n  style_shield_cmd: \"/path/to/mist-wrapper\"",
	}

	packaging := buildPackagingGuide(engine, buildCmd)

	nextZH := "进入「资产快处与导出」拖入一张贴图或配置表即可立即导出带水印成品，或进入「加密发版向导」走完 4 步发版闭环。"
	nextEN := "Open Quick Protect & Export to watermark and download assets immediately, or use the 4-step Release Pipeline for encrypted builds."
	if cfg == nil {
		nextZH = "先点击「一键初始化项目」创建 gameseal.yaml 与本地 0600 私钥。"
		nextEN = "Initialize this directory first to generate gameseal.yaml and your local 0600 key."
	}

	return ToolchainReport{
		Engine:           engine,
		ActiveWMProvider: activeProv,
		BuiltinLibraries: builtins,
		ExternalWheels:   []ExternalWheelStatus{obfuz, gdmaim, bw, style},
		Packaging:        packaging,
		NextActionZH:     nextZH,
		NextActionEN:     nextEN,
	}
}

// GenerateGodotPCKKey generates a cryptographically random 64-hex (256-bit)
// key formatted for Godot's SCRIPT_AES256_ENCRYPTION_KEY environment variable.
func GenerateGodotPCKKey() (string, string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", "", err
	}
	hexKey := hex.EncodeToString(raw[:])
	snippet := fmt.Sprintf("# 1. Export template compilation / CI env (NEVER commit this key):\nexport SCRIPT_AES256_ENCRYPTION_KEY=%s\n\n# 2. export_presets.cfg:\nencrypt_pck=true\nencrypt_directory=true\n", hexKey)
	return hexKey, snippet, nil
}

func buildPackagingGuide(engine, buildCmd string) PackagingGuide {
	switch engine {
	case "unity":
		wrap := `gameseal wrap --build-id v1.0.0 -- Unity -batchmode -quit -projectPath . -executeMethod BuildScript.PerformBuild`
		if buildCmd != "" {
			wrap = `gameseal wrap --build-id v1.0.0 -- ` + buildCmd
		}
		return PackagingGuide{
			Engine:       "unity",
			WrapCommand:  wrap,
			HasBuildCmd:  buildCmd != "",
			BuildCommand: buildCmd,
			ChecklistZH: []string{
				"确认 Player Settings → Scripting Backend 已切换为 IL2CPP（禁用 Mono）",
				"确认已关闭 Development Build / Script Debugging，且发版目录无 *.pdb 符号文件",
				"推荐接入 Obfuz 对核心 C# 程序集进行混淆与内存加密",
				"执行 Stage Apply 后在 Unity 点 Build（或直接运行上方 gameseal wrap 命令），打包完成后点击一键安全还原源工程",
			},
			ChecklistEN: []string{
				"Ensure Player Settings → Scripting Backend is set to IL2CPP (never Mono)",
				"Disable Development Build & Script Debugging; strip all *.pdb symbol files",
				"Integrate Obfuz (MIT) to obfuscate Assembly-CSharp and encrypt runtime constants",
				"Run Stage Apply → Build in Unity (or run `gameseal wrap` above) → Restore source tree cleanly",
			},
		}
	case "godot":
		wrap := `gameseal wrap --build-id v1.0.0 -- godot --headless --export-release "Windows Desktop" build/game.exe`
		if buildCmd != "" {
			wrap = `gameseal wrap --build-id v1.0.0 -- ` + buildCmd
		}
		return PackagingGuide{
			Engine:       "godot",
			WrapCommand:  wrap,
			HasBuildCmd:  buildCmd != "",
			BuildCommand: buildCmd,
			ChecklistZH: []string{
				"确认使用 Release 导出模板，并在 export_presets.cfg 开启 encrypt_pck=true 与 encrypt_directory=true",
				"使用带 SCRIPT_AES256_ENCRYPTION_KEY 编译的自定义导出模板，彻底废掉 GDRE Tools 一键解包",
				"推荐启用 addons/gdmaim 对 GDScript 进行标识符混淆",
				"执行 Stage Apply 后在 Godot 导出（或直接运行上方 gameseal wrap 命令），导出结束后自动 100% 还原源工程",
			},
			ChecklistEN: []string{
				"Use a Release export template with encrypt_pck=true & encrypt_directory=true in export_presets.cfg",
				"Build a custom export template with SCRIPT_AES256_ENCRYPTION_KEY to block GDRE Tools",
				"Enable addons/gdmaim to obfuscate exported GDScript",
				"Run Stage Apply → Export in Godot (or run `gameseal wrap` above) → Restore source tree cleanly",
			},
		}
	default:
		wrap := `gameseal wrap --build-id v1.0.0 -- ./scripts/build-release.sh`
		if buildCmd != "" {
			wrap = `gameseal wrap --build-id v1.0.0 -- ` + buildCmd
		}
		return PackagingGuide{
			Engine:       engine,
			WrapCommand:  wrap,
			HasBuildCmd:  buildCmd != "",
			BuildCommand: buildCmd,
			ChecklistZH: []string{
				"发版前运行 Audit 清理调试符号（.pdb/.mdb）与明文密钥（.env/.gameseal.key）",
				"方式 A：使用 `gameseal wrap -- <你的打包命令>` 自动完成注入 → 打包 → 崩溃安全的 100% 还原",
				"方式 B：在「资产快处与导出」直接导出带水印/金丝雀的独立成品目录或 ZIP 给任意打包工具（如 RPG Maker / Cocos / 自研引擎）",
			},
			ChecklistEN: []string{
				"Run Audit before shipping to eliminate debug symbols (.pdb/.mdb) and plaintext secrets",
				"Option A: Use `gameseal wrap -- <your-build-cmd>` for automatic inject → package → crash-safe restore",
				"Option B: Use Quick Protect & Export to export a standalone watermarked folder or ZIP for any engine",
			},
		}
	}
}

func detectObfuz(projectDir string) bool {
	if detectDir(filepath.Join(projectDir, "Assets", "Obfuz")) {
		return true
	}
	b, err := os.ReadFile(filepath.Join(projectDir, "Packages", "manifest.json"))
	return err == nil && strings.Contains(strings.ToLower(string(b)), "obfuz")
}

func detectGodotPCKEncrypt(projectDir string) bool {
	b, err := os.ReadFile(filepath.Join(projectDir, "export_presets.cfg"))
	return err == nil && strings.Contains(string(b), "encrypt_pck=true")
}

func detectDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func detectBlindWatermark(ctx context.Context, customCmd string) (bool, string) {
	if customCmd != "" && detectCommandExecutable(customCmd) {
		return true, customCmd
	}
	py, err := exec.LookPath("python3")
	if err != nil {
		return false, ""
	}
	tctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	//nolint:gosec // G204: probing local python3 blind_watermark availability with constant args.
	cmd := exec.CommandContext(tctx, py, "-c", "import blind_watermark; print('ok')")
	cmd.Env = SanitizedEnv(os.Environ())
	if out, err := cmd.Output(); err == nil && strings.Contains(string(out), "ok") {
		return true, "python3 -m blind_watermark"
	}
	return false, ""
}

func detectCommandExecutable(cmdLine string) bool {
	fields := strings.Fields(cmdLine)
	if len(fields) == 0 {
		return false
	}
	if _, err := os.Stat(fields[0]); err == nil {
		return true
	}
	_, err := exec.LookPath(fields[0])
	return err == nil
}

func boolText(cond bool, yes, no string) string {
	if cond {
		return yes
	}
	return no
}
