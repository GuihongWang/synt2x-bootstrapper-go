package main

import (
	"crypto/md5"
	"crypto/sha1"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/cheggaaa/pb/v3"
	"github.com/fatih/color"
	"github.com/mholt/archiver/v3"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"golang.org/x/term"
)

const (
	baseURL          = "synt2x.xyz"                     // 基础 URL
	fallbackSetupURL = "d2f3pa9j0u8v6f.cloudfront.net" // 备用设置 URL
)

// 构建时变量，模拟 Rust 的 include_str! 和 env!
var (
	buildDate            = "2025-08-20"             // 构建日期，需替换为实际值
	cargoPkgVersion      = "bta1.0.0"                  // 版本号，需替换为实际值
	bootstrapperFilename = "SyntaxPlayerLauncher.exe" // 引导程序文件名
)

func init() {
	// 为非 Windows 系统设置引导程序文件名
	if runtime.GOOS != "windows" {
		bootstrapperFilename = "SyntaxPlayerLinuxLauncher"
	}
}

// info 打印信息日志
func info(message string) {
	timeStr := time.Now().Format("15:04:05")
	fmt.Printf("[%s] [%s] %s\n", color.BlueString(timeStr), color.GreenString("INFO"), message)
}

// errorMsg 打印错误日志并退出
func errorMsg(message string) {
	timeStr := time.Now().Format("15:04:05")
	fmt.Printf("[%s] [%s] %s\n", color.BlueString(timeStr), color.RedString("ERROR"), message)
	os.Exit(1)
}

// debug 打印调试日志
func debug(message string) {
	timeStr := time.Now().Format("15:04:05")
	fmt.Printf("[%s] [%s] %s\n", color.BlueString(timeStr), color.YellowString("DEBUG"), message)
}

// httpGet 执行 HTTP GET 请求
func httpGet(client *http.Client, url string, debugMode bool) (string, error) {
	if debugMode {
		info(fmt.Sprintf("[DEBUG MODE] 模拟 GET 请求 %s，返回模拟版本 1.0.0", color.CyanString(url)))
		return "1.0.0", nil
	}
	debug(fmt.Sprintf("%s %s", color.GreenString("GET"), color.CyanString(url)))
	resp, err := client.Get(url)
	if err != nil {
		debug(fmt.Sprintf("无法获取 %s", color.CyanString(url)))
		return "", fmt.Errorf("执行 GET 请求失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("读取响应内容失败: %w", err)
	}
	return string(body), nil
}

// downloadFile 下载文件并显示进度条
func downloadFile(client *http.Client, url, path string, debugMode bool) error {
	if debugMode {
		info(fmt.Sprintf("[DEBUG MODE] 模拟下载 %s 到 %s", color.CyanString(url), color.CyanString(path)))
		return nil
	}
	debug(fmt.Sprintf("%s %s", color.GreenString("GET"), color.CyanString(url)))
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("获取 %s 失败: %w", url, err)
	}
	defer resp.Body.Close()

	contentLength := resp.ContentLength
	debug(fmt.Sprintf("内容长度: %d", contentLength))

	timeStr := time.Now().Format("15:04:05")
	progressBar := pb.Full.Start64(contentLength)
	progressBar.SetTemplateString(fmt.Sprintf("[%s] [%s] 正在下载 %s\n{%%s} [%%b%%s%%b] %%c/%%t (%%e)",
		color.BlueString(timeStr), color.GreenString("INFO"), color.CyanString(url)))
	progressBar.SetWriter(os.Stdout)

	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("创建文件 %s 失败: %w", path, err)
	}
	defer file.Close()

	reader := progressBar.NewProxyReader(resp.Body)
	if _, err := io.Copy(file, reader); err != nil {
		return fmt.Errorf("写入文件 %s 失败: %w", path, err)
	}

	progressBar.Finish()
	info(fmt.Sprintf("完成下载 %s", color.GreenString(url)))
	return nil
}

// downloadFilePrefix 使用 URL 的 MD5 哈希作为文件名下载文件
func downloadFilePrefix(client *http.Client, url, pathPrefix string, debugMode bool) (string, error) {
	hash, err := generateMD5(url)
	if err != nil {
		return "", fmt.Errorf("生成 MD5 失败: %w", err)
	}
	path := filepath.Join(pathPrefix, hash)
	if err := downloadFile(client, url, path, debugMode); err != nil {
		return "", err
	}
	return path, nil
}

// generateMD5 计算输入字符串的 MD5 哈希
func generateMD5(input string) (string, error) {
	hash := md5.Sum([]byte(input))
	return fmt.Sprintf("%x", hash), nil
}

// createFolderIfNotExists 如果目录不存在则创建
func createFolderIfNotExists(path string, debugMode bool) error {
	if debugMode {
		info(fmt.Sprintf("[DEBUG MODE] 模拟创建目录 %s", color.CyanString(path)))
		return nil
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		info(fmt.Sprintf("创建目录 %s", color.CyanString(path)))
		return os.MkdirAll(path, 0755)
	}
	return nil
}

// getSHA1HashOfFile 计算文件的 SHA1 哈希
func getSHA1HashOfFile(path string, debugMode bool) (string, error) {
	if debugMode {
		info(fmt.Sprintf("[DEBUG MODE] 模拟计算文件 %s 的 SHA1 哈希", color.CyanString(path)))
		return "simulated-hash", nil
	}
	file, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("打开文件 %s 失败: %w", path, err)
	}
	defer file.Close()

	hasher := sha1.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", fmt.Errorf("计算文件 %s 的哈希失败: %w", path, err)
	}
	hash := hasher.Sum(nil)
	return fmt.Sprintf("%x", hash), nil
}

// getInstallationDirectory 获取安装目录
func getInstallationDirectory(debugMode bool) (string, error) {
	if debugMode {
		return "C:\\Users\\DebugUser\\AppData\\Local\\Syntax", nil
	}
	dataDir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("获取用户缓存目录失败: %w", err)
	}
	return filepath.Join(dataDir, "Syntax"), nil
}

// registerProtocol 注册 synt2x-player 协议（Windows 注册表或 Linux .desktop 文件）
func registerProtocol(latestBootstrapperPath, cargoPkgVersion string, debugMode bool) error {
	if debugMode {
		info(fmt.Sprintf("[DEBUG MODE] 模拟注册 synt2x-player 协议到 %s", color.CyanString(latestBootstrapperPath)))
		return nil
	}
	if runtime.GOOS == "windows" {
		k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Classes`, registry.ALL_ACCESS)
		if err != nil {
			return fmt.Errorf("无法打开注册表键: %w", err)
		}
		defer k.Close()

		syntaxPlayer, _, err := registry.CreateKey(k, `synt2x-player`, registry.ALL_ACCESS)
		if err != nil {
			return fmt.Errorf("无法创建 synt2x-player 注册表键: %w", err)
		}
		defer syntaxPlayer.Close()

		if err := syntaxPlayer.SetStringValue("", "URL: Syntax Protocol"); err != nil {
			return fmt.Errorf("无法设置注册表值: %w", err)
		}
		if err := syntaxPlayer.SetStringValue("URL Protocol", ""); err != nil {
			return fmt.Errorf("无法设置 URL 协议: %w", err)
		}

		defaultIcon, _, err := registry.CreateKey(syntaxPlayer, `DefaultIcon`, registry.ALL_ACCESS)
		if err != nil {
			return fmt.Errorf("无法创建 DefaultIcon 键: %w", err)
		}
		defer defaultIcon.Close()
		if err := defaultIcon.SetStringValue("", fmt.Sprintf(`"%s",0`, latestBootstrapperPath)); err != nil {
			return fmt.Errorf("无法设置 DefaultIcon 值: %w", err)
		}

		shell, _, err := registry.CreateKey(syntaxPlayer, `shell`, registry.ALL_ACCESS)
		if err != nil {
			return fmt.Errorf("无法创建 shell 键: %w", err)
		}
		defer shell.Close()

		open, _, err := registry.CreateKey(shell, `open`, registry.ALL_ACCESS)
		if err != nil {
			return fmt.Errorf("无法创建 open 键: %w", err)
		}
		defer open.Close()

		command, _, err := registry.CreateKey(open, `command`, registry.ALL_ACCESS)
		if err != nil {
			return fmt.Errorf("无法创建 command 键: %w", err)
		}
		defer command.Close()
		if err := command.SetStringValue("", fmt.Sprintf(`"%s" "%%1"`, latestBootstrapperPath)); err != nil {
			return fmt.Errorf("无法设置 command 值: %w", err)
		}
	} else {
		desktopFileContent := fmt.Sprintf(`[Desktop Entry]
Name=Syntax Launcher
Exec=%s %%u
Icon=%s
Type=Application
Terminal=true
Version=%s
MimeType=x-scheme-handler/synt2x-player;`, latestBootstrapperPath, latestBootstrapperPath, cargoPkgVersion)

		desktopCacheDir, desktopErr := os.UserCacheDir()
		if desktopErr != nil {
			return fmt.Errorf("无法获取用户缓存目录: %w", desktopErr)
		}
		desktopFilePath := filepath.Join(desktopCacheDir, "applications", "synt2x-player.desktop")
		if err := os.WriteFile(desktopFilePath, []byte(desktopFileContent), 0644); err != nil {
			return fmt.Errorf("无法写入桌面文件: %w", err)
		}
	}
	return nil
}

// isWindowsBelow8 检查系统是否低于 Windows 8
func isWindowsBelow8() bool {
	if runtime.GOOS != "windows" {
		return false
	}
	ver, err := windows.GetVersion()
	if err != nil {
		debug(fmt.Sprintf("无法获取 Windows 版本: %v", err))
		return false // 默认假设不是低版本
	}
	major := ver >> 16 & 0xFFFF
	minor := ver >> 8 & 0xFF
	// Windows 7: 6.1, XP: 5.1, 8: 6.2, 10: 10.0
	return major < 6 || (major == 6 && minor < 2)
}

// copySelfToBootstrapperPath 将当前程序复制到目标路径并重命名
func copySelfToBootstrapperPath(currentExePath, targetPath string, args []string, debugMode bool) error {
	if debugMode {
		info(fmt.Sprintf("[DEBUG MODE] 模拟复制 %s 到 %s", color.CyanString(currentExePath), color.CyanString(targetPath)))
		return nil
	}
	if currentExePath == targetPath {
		return nil // 已在目标路径，无需复制
	}

	// 读取当前可执行文件
	data, err := os.ReadFile(currentExePath)
	if err != nil {
		return fmt.Errorf("无法读取当前可执行文件 %s: %w", currentExePath, err)
	}

	// 确保目标目录存在
	if err := createFolderIfNotExists(filepath.Dir(targetPath), debugMode); err != nil {
		return fmt.Errorf("无法创建目标目录 %s: %w", filepath.Dir(targetPath), err)
	}

	// 写入目标路径
	if err := os.WriteFile(targetPath, data, 0755); err != nil {
		return fmt.Errorf("无法写入目标文件 %s: %w", targetPath, err)
	}

	info(fmt.Sprintf("已将程序复制到 %s", color.CyanString(targetPath)))

	// 启动新程序
	cmd := exec.Command(targetPath, args[1:]...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("无法启动新程序 %s: %w", targetPath, err)
	}
	return nil
}

// showClientSelectionMenu 显示客户端选择菜单
func showClientSelectionMenu() []string {
	options := []string{"All in", "2012", "2014", "2015", "2016", "2018", "2020", "2021", "2022"}
	selected := make(map[string]bool)
	selected["All in"] = true // 默认选中 All in
	cursor := 0               // 当前高亮选项的索引

	// 启用终端原始模式
	var oldState *term.State
	var err error
	if runtime.GOOS == "windows" {
		// Windows 下使用 term 包启用原始模式
		handle := int(os.Stdin.Fd())
		if term.IsTerminal(handle) {
			oldState, err = term.MakeRaw(handle)
			if err != nil {
				fmt.Fprintf(os.Stderr, "无法启用终端原始模式: %v\n", err)
			}
			defer term.Restore(handle, oldState)
		}
	}

	// 显示菜单（不清屏，保留 ASCII 徽标和日志）
	fmt.Println("\n请选择要安装的客户端（上下箭头移动，空格键选择/取消，退格键取消所有选择，回车确认，输入 1-9 直接选择）：")
	fmt.Println("客户端选择菜单：")
	for i, opt := range options {
		var marker string
		if selected[opt] {
			marker = color.GreenString("X")
		} else {
			marker = " "
		}
		if i == cursor {
			fmt.Printf("[%d] [%s] %s\n", i+1, marker, color.YellowString(opt))
		} else {
			fmt.Printf("[%d] [%s] %s\n", i+1, marker, opt)
		}
	}
	fmt.Println("\n提示：上下箭头移动，空格键选择/取消，退格键取消所有选择，回车确认，输入 1-9 直接选择")

	// 计算选项开始的行号（假设 ASCII 徽标 10 行，日志 1 行，空行 1 行，提示 1 行，标题 1 行，选项从第 15 行开始）
	startLine := 15
	for {
		// 读取键盘输入
		var input [3]byte
		n, err := os.Stdin.Read(input[:])
		if err != nil {
			fmt.Fprintf(os.Stderr, "读取输入失败: %v\n", err)
			continue
		}

		// 处理输入
		needUpdate := false
		if n == 1 {
			// 单字节输入
			switch input[0] {
			case 32: // 空格键
				opt := options[cursor]
				selected[opt] = !selected[opt]
				if opt == "All in" && selected[opt] {
					for _, o := range options[1:] {
						selected[o] = false
					}
				} else if opt != "All in" && selected[opt] {
					selected["All in"] = false
				}
				needUpdate = true
			case 8: // 退格键
				for _, opt := range options {
					selected[opt] = false
				}
				selected["All in"] = true
				cursor = 0
				needUpdate = true
			case 13: // 回车键
				var result []string
				if selected["All in"] {
					return options[1:] // 返回所有年份
				}
				for _, opt := range options[1:] {
					if selected[opt] {
						result = append(result, opt)
					}
				}
				if len(result) == 0 {
					fmt.Printf("\033[%d;1H\033[K", startLine+len(options)+2) // 清除提示行
					fmt.Print("未选择任何客户端，默认安装所有客户端")
					time.Sleep(1 * time.Second)
					return options[1:]
				}
				return result
			case 49, 50, 51, 52, 53, 54, 55, 56, 57: // 数字键 1-9
				num := int(input[0] - '0')
				if num >= 1 && num <= len(options) {
					cursor = num - 1
					opt := options[cursor]
					selected[opt] = !selected[opt]
					if opt == "All in" && selected[opt] {
						for _, o := range options[1:] {
							selected[o] = false
						}
					} else if opt != "All in" && selected[opt] {
						selected["All in"] = false
					}
					needUpdate = true
				}
			}
		} else if n >= 2 && input[0] == 0x1B && input[1] == 0x5B {
			// 箭头键序列 (ESC [ A 或 ESC [ B)
			if n == 3 && input[2] == 0x41 { // 上箭头
				if cursor > 0 {
					cursor--
					needUpdate = true
				}
			} else if n == 3 && input[2] == 0x42 { // 下箭头
				if cursor < len(options)-1 {
					cursor++
					needUpdate = true
				}
			}
		}

		// 仅在需要时更新菜单
		if needUpdate {
			// 移动光标到选项开始行
			fmt.Printf("\033[%d;1H", startLine)
			for i, opt := range options {
				var marker string
				if selected[opt] {
					marker = color.GreenString("X")
				} else {
					marker = " "
				}
				// 清除当前行
				fmt.Print("\033[K")
				if i == cursor {
					fmt.Printf("[%d] [%s] %s\n", i+1, marker, color.YellowString(opt))
				} else {
					fmt.Printf("[%d] [%s] %s\n", i+1, marker, opt)
				}
			}
			// 移动光标回提示行
			fmt.Printf("\033[%d;1H", startLine+len(options)+2)
		}
	}
}

func main() {
	// 检查 -dbgcl 参数
	debugMode := false
	args := os.Args
	for _, arg := range args {
		if arg == "-dbgcl" {
			debugMode = true
			info("[DEBUG MODE] 模拟首次运行环境，不执行文件操作或下载")
			break
		}
	}

	// 初始化变量
	var installationDirectory, versionsDirectory, tempDownloadsDirectory, currentVersionDirectory, latestBootstrapperPath, latestClientVersion string
	if debugMode {
		installationDirectory = "C:\\Users\\DebugUser\\AppData\\Local\\Syntax"
		latestClientVersion = "1.0.0"
		versionsDirectory = filepath.Join(installationDirectory, "Versions")
		tempDownloadsDirectory = filepath.Join(installationDirectory, "Downloads")
		currentVersionDirectory = filepath.Join(versionsDirectory, latestClientVersion)
		latestBootstrapperPath = filepath.Join(currentVersionDirectory, bootstrapperFilename)
	} else {
		// 清除终端
		if runtime.GOOS == "windows" {
			cmd := exec.Command("cmd", "/c", "cls")
			cmd.Stdout = os.Stdout
			if err := cmd.Run(); err != nil {
				errorMsg(fmt.Sprintf("无法清除终端: %v", err))
			}
		} else {
			cmd := exec.Command("clear")
			cmd.Stdout = os.Stdout
			if err := cmd.Run(); err != nil {
				errorMsg(fmt.Sprintf("无法清除终端: %v", err))
			}
		}
	}

	// 启动文本
	startupText := fmt.Sprintf(`
    .d8888b. Y88b   d88P  888b    888 88888888888     d8888 Y88b   d88P 
    d88P  Y88b Y88b d88P  8888b   888     888        d88888  Y88b d88P  
    Y88b.       Y88o88P   88888b  888     888       d88P888   Y88o88P   
     "Y888b.     Y888P    888Y88b 888     888      d88P 888    Y888P    
        "Y88b.    888     888 Y88b888     888     d88P  888    d888b    
          "888    888     888  Y88888     888    d88P   888   d88888b   
    Y88b  d88P    888     888   Y8888     888   d8888888888  d88P Y88b  
    "Y8888P"     888     888    Y888     888  d88P     888 d88P   Y88b
     
   %s | 构建日期: %s | 版本: %s`, baseURL, buildDate, cargoPkgVersion)

	// 居中显示启动文本
	terminalWidth := 80
	for _, line := range strings.Split(startupText, "\n") {
		spaces := (terminalWidth - len(line)) / 2
		if spaces < 0 {
			spaces = 0
		}
		fmt.Printf("%s%s\n", strings.Repeat(" ", spaces), color.MagentaString(line))
	}

	client := &http.Client{}
	setupURL := "setup.synt2x.xyz"

	if !debugMode {
		debug(fmt.Sprintf("设置服务器: %s | 基础服务器: %s", color.CyanString(setupURL), color.CyanString(baseURL)))
		debug("从设置服务器获取最新客户端版本")

		// 获取最新客户端版本
		var err error
		latestClientVersion, err = httpGet(client, fmt.Sprintf("https://%s/version", setupURL), debugMode)
		if err != nil {
			errorMsg(fmt.Sprintf("无法从设置服务器获取最新客户端版本: %v，尝试使用备用服务器 %s", err, color.CyanString(fallbackSetupURL)))
			latestClientVersion, err = httpGet(client, fmt.Sprintf("https://%s/version", fallbackSetupURL), debugMode)
			if err != nil {
				errorMsg(fmt.Sprintf("无法从备用服务器获取最新客户端版本: %v，请检查网络连接", err))
				time.Sleep(10 * time.Second)
				os.Exit(0)
			}
			info(fmt.Sprintf("从备用服务器成功获取最新客户端版本: %s", color.CyanString(fallbackSetupURL)))
			debug(fmt.Sprintf("最新客户端版本: %s", color.CyanString(latestClientVersion)))
			setupURL = fallbackSetupURL
		} else {
			debug(fmt.Sprintf("最新客户端版本: %s", color.CyanString(latestClientVersion)))
		}

		info(fmt.Sprintf("最新客户端版本: %s", color.CyanString(latestClientVersion)))
		debug(fmt.Sprintf("设置服务器: %s", color.CyanString(setupURL)))

		// 获取安装目录
		installationDirectory, err = getInstallationDirectory(debugMode)
		if err != nil {
			errorMsg(fmt.Sprintf("无法获取安装目录: %v", err))
		}
		debug(fmt.Sprintf("安装目录: %s", color.CyanString(installationDirectory)))
		if err := createFolderIfNotExists(installationDirectory, debugMode); err != nil {
			errorMsg(fmt.Sprintf("无法创建安装目录: %v", err))
		}

		versionsDirectory = filepath.Join(installationDirectory, "Versions")
		debug(fmt.Sprintf("版本目录: %s", color.CyanString(versionsDirectory)))
		if err := createFolderIfNotExists(versionsDirectory, debugMode); err != nil {
			errorMsg(fmt.Sprintf("无法创建版本目录: %v", err))
		}

		tempDownloadsDirectory = filepath.Join(installationDirectory, "Downloads")
		debug(fmt.Sprintf("临时下载目录: %s", color.CyanString(tempDownloadsDirectory)))
		if err := createFolderIfNotExists(tempDownloadsDirectory, debugMode); err != nil {
			errorMsg(fmt.Sprintf("无法创建临时下载目录: %v", err))
		}

		currentVersionDirectory = filepath.Join(versionsDirectory, latestClientVersion)
		debug(fmt.Sprintf("当前版本目录: %s", color.CyanString(currentVersionDirectory)))
		if err := createFolderIfNotExists(currentVersionDirectory, debugMode); err != nil {
			errorMsg(fmt.Sprintf("无法创建当前版本目录: %v", err))
		}

		latestBootstrapperPath = filepath.Join(currentVersionDirectory, bootstrapperFilename)
		currentExePath, err := os.Executable()
		if err != nil {
			errorMsg(fmt.Sprintf("无法获取当前可执行文件路径: %v", err))
		}

		// 检查系统版本并处理引导程序
		if isWindowsBelow8() {
			// 低于 Windows 8：复制自身到 latestBootstrapperPath
			if err := copySelfToBootstrapperPath(currentExePath, latestBootstrapperPath, args, debugMode); err != nil {
				errorMsg(fmt.Sprintf("无法复制自身到 %s: %v", latestBootstrapperPath, err))
			}
		} else {
			// Windows 8 及以上：下载最新引导程序
			if !strings.HasPrefix(currentExePath, currentVersionDirectory) {
				if _, err := os.Stat(latestBootstrapperPath); os.IsNotExist(err) {
					info("正在下载最新引导程序")
					if err := downloadFile(client, fmt.Sprintf("https://%s/%s-%s", setupURL, latestClientVersion, bootstrapperFilename), latestBootstrapperPath, debugMode); err != nil {
						errorMsg(fmt.Sprintf("无法下载引导程序: %v", err))
					}
				}

				latestBootstrapperHash, err := getSHA1HashOfFile(latestBootstrapperPath, debugMode)
				if err != nil {
					errorMsg(fmt.Sprintf("无法计算最新引导程序哈希: %v", err))
				}
				currentExeHash, err := getSHA1HashOfFile(currentExePath, debugMode)
				if err != nil {
					errorMsg(fmt.Sprintf("无法计算当前可执行文件哈希: %v", err))
				}

				debug(fmt.Sprintf("最新引导程序哈希: %s", color.CyanString(latestBootstrapperHash)))
				debug(fmt.Sprintf("当前引导程序哈希: %s", color.CyanString(currentExeHash)))

				if latestBootstrapperHash != currentExeHash {
					info("启动最新引导程序")
					cmd := exec.Command(latestBootstrapperPath, args[1:]...)
					if err := cmd.Start(); err != nil {
						debug(fmt.Sprintf("引导程序启动失败，错误: %v", err))
						info("发现引导程序损坏！正在重新下载...")
						if err := os.Remove(latestBootstrapperPath); err != nil {
							errorMsg(fmt.Sprintf("无法删除损坏的引导程序: %v", err))
						}
						if err := downloadFile(client, fmt.Sprintf("https://%s/%s-%s", setupURL, latestClientVersion, bootstrapperFilename), latestBootstrapperPath, debugMode); err != nil {
							errorMsg(fmt.Sprintf("无法重新下载引导程序: %v", err))
						}
						if err := cmd.Start(); err != nil {
							errorMsg("引导程序仍然损坏。")
							time.Sleep(20 * time.Second)
							os.Exit(1)
						}
						time.Sleep(20 * time.Second)
					}
					os.Exit(0)
				}
			}
		}

		// Linux：设置引导程序为可执行
		if runtime.GOOS != "windows" {
			if err := exec.Command("chmod", "+x", latestBootstrapperPath).Run(); err != nil {
				errorMsg(fmt.Sprintf("无法设置引导程序为可执行: %v", err))
			}
		}
	}

	// 解析命令行参数
	var launchMode, authenticationTicket, joinScript, clientYear string
	hasClientYear := false
	if len(args) > 1 {
		for _, arg := range args[1:] {
			if arg == "-dbgcl" {
				continue
			}
			mainArgs := strings.Replace(arg, "synt2x-player://", "", 1)
			argParts := strings.Split(mainArgs, "+")

			for _, part := range argParts {
				parts := strings.SplitN(part, ":", 2)
				key := parts[0]
				value := ""
				if len(parts) > 1 {
					value = parts[1]
				}
				debug(fmt.Sprintf("%s: %s", color.CyanString(key), color.CyanString(value)))
				switch key {
				case "launchmode":
					launchMode = value
				case "gameinfo":
					authenticationTicket = value
				case "placelauncherurl":
					joinScript = value
				case "clientyear":
					clientYear = value
					hasClientYear = true
				}
			}
		}
	}

	// 检查 AppSettings.xml 是否存在以确定是否首次启动
	appSettingsPath := filepath.Join(currentVersionDirectory, "AppSettings.xml")
	isFirstRun := debugMode // -dbgcl 强制模拟首次运行
	if !debugMode {
		if _, err := os.Stat(appSettingsPath); os.IsNotExist(err) {
			isFirstRun = true
		}
	}

	// 如果指定了 clientyear，检查对应客户端是否存在
	if hasClientYear && launchMode == "play" {
		clientExecutablePath := filepath.Join(currentVersionDirectory, "Client"+clientYear, "SyntaxPlayerBeta.exe")
		if debugMode {
			info(fmt.Sprintf("[DEBUG MODE] 模拟检查客户端 %s 是否存在", color.CyanString(clientExecutablePath)))
			info("[DEBUG MODE] 假设客户端不存在，将下载")
		} else {
			if _, err := os.Stat(clientExecutablePath); err == nil {
				// 客户端存在，直接启动
				info("正在启动 SYNTAX")
				var cmd *exec.Cmd
				if runtime.GOOS == "windows" {
					cmd = exec.Command(clientExecutablePath, "--play", "--authenticationUrl", fmt.Sprintf("https://%s/Login/Negotiate.ashx", baseURL), "--authenticationTicket", authenticationTicket, "--joinScriptUrl", joinScript)
					if err := cmd.Start(); err != nil {
						errorMsg(fmt.Sprintf("无法启动 SYNTAX: %v", err))
					}
					time.Sleep(5 * time.Second)
				} else {
					customWine := "wine"
					winePathFile := filepath.Join(installationDirectory, "winepath.txt")
					if data, err := os.ReadFile(winePathFile); err == nil {
						customWine = strings.TrimSpace(string(data))
						info(fmt.Sprintf("使用自定义 wine 二进制文件: %s", color.CyanString(customWine)))
					} else {
						info("未指定自定义 wine 二进制文件，使用默认 wine 命令")
						info(fmt.Sprintf("如果您想使用自定义 wine 二进制文件，请在 %s 创建一个包含 wine 二进制路径的文件", winePathFile))
					}
					cmd = exec.Command(customWine, clientExecutablePath, "--play", "--authenticationUrl", fmt.Sprintf("https://%s/Login/Negotiate.ashx", baseURL), "--authenticationTicket", authenticationTicket, "--joinScriptUrl", joinScript)
					if err := cmd.Run(); err != nil {
						errorMsg(fmt.Sprintf("通过 wine 启动 SYNTAX 失败: %v", err))
					}
					time.Sleep(1 * time.Second)
				}
				os.Exit(0)
			}
		}
	}

	// 首次启动或需要下载客户端
	var selectedYears []string
	if isFirstRun {
		if hasClientYear {
			selectedYears = []string{clientYear} // 仅下载指定的 clientyear
		} else {
			info("首次启动，请选择要安装的客户端版本")
			selectedYears = showClientSelectionMenu()
			info(fmt.Sprintf("[DEBUG MODE] 模拟选择客户端版本: %s", strings.Join(selectedYears, ", ")))
		}
	} else if hasClientYear {
		selectedYears = []string{clientYear} // 下载指定的 clientyear
	} else {
		selectedYears = []string{"2012", "2014", "2015", "2016", "2018", "2020", "2021", "2022"} // 默认下载所有
	}

	// 下载和解压客户端文件
	if isFirstRun || hasClientYear {
		info("正在下载最新客户端文件，这可能需要一些时间。")
		if !debugMode {
			entries, err := os.ReadDir(currentVersionDirectory)
			if err != nil {
				errorMsg(fmt.Sprintf("无法读取当前版本目录: %v", err))
			}
			for _, entry := range entries {
				path := filepath.Join(currentVersionDirectory, entry.Name())
				if path != latestBootstrapperPath {
					if entry.IsDir() {
						if err := os.RemoveAll(path); err != nil {
							errorMsg(fmt.Sprintf("无法删除目录 %s: %v", path, err))
						}
					} else {
						if err := os.Remove(path); err != nil {
							errorMsg(fmt.Sprintf("无法删除文件 %s: %v", path, err))
						}
					}
				}
			}
		} else {
			info(fmt.Sprintf("[DEBUG MODE] 模拟清理当前版本目录 %s", color.CyanString(currentVersionDirectory)))
		}

		versionURLPrefix := fmt.Sprintf("https://%s/%s-", setupURL, latestClientVersion)
		clientZips := make(map[string]string)
		for _, year := range selectedYears {
			clientZips[year] = versionURLPrefix + year + "client.zip"
		}

		zipPaths := make(map[string]string)
		for year, url := range clientZips {
			zipPath, err := downloadFilePrefix(client, url, tempDownloadsDirectory, debugMode)
			if err != nil {
				errorMsg(fmt.Sprintf("无法下载 %s 客户端: %v", year, err))
			}
			zipPaths[year] = zipPath
		}

		info("下载完成，开始解压文件。")

		extractToDir := func(zipFile, targetDir string, debugMode bool) error {
			if debugMode {
				info(fmt.Sprintf("[DEBUG MODE] 模拟解压 %s 到 %s", color.CyanString(zipFile), color.CyanString(targetDir)))
				return nil
			}
			info(fmt.Sprintf("正在解压 %s 到 %s", color.CyanString(zipFile), color.CyanString(targetDir)))
			return archiver.Unarchive(zipFile, targetDir)
		}

		for year, zipPath := range zipPaths {
			clientDir := filepath.Join(currentVersionDirectory, "Client"+year)
			if err := createFolderIfNotExists(clientDir, debugMode); err != nil {
				errorMsg(fmt.Sprintf("无法创建 Client%s 目录: %v", year, err))
			}
			if err := extractToDir(zipPath, clientDir, debugMode); err != nil {
				errorMsg(fmt.Sprintf("无法解压 Client%s: %v", year, err))
			}
		}

		info("解压完成，正在清理。")
		if !debugMode {
			if err := os.RemoveAll(tempDownloadsDirectory); err != nil {
				errorMsg(fmt.Sprintf("无法清理临时下载目录: %v", err))
			}
		} else {
			info(fmt.Sprintf("[DEBUG MODE] 模拟清理临时下载目录 %s", color.CyanString(tempDownloadsDirectory)))
		}

		// 注册协议
		info("正在安装 synt2x-player 协议")
		if err := registerProtocol(latestBootstrapperPath, cargoPkgVersion, debugMode); err != nil {
			errorMsg(err.Error())
		}

		// 写入 AppSettings.xml
		appSettingsXML := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<Settings>
	<ContentFolder>content</ContentFolder>
	<BaseUrl>http://%s</BaseUrl>
</Settings>`, baseURL)
		if !debugMode {
			if err := os.WriteFile(appSettingsPath, []byte(appSettingsXML), 0644); err != nil {
				errorMsg(fmt.Sprintf("无法写入 AppSettings.xml: %v", err))
			}
		} else {
			info(fmt.Sprintf("[DEBUG MODE] 模拟写入 AppSettings.xml 到 %s", color.CyanString(appSettingsPath)))
		}

		// 清理旧版本目录
		if !debugMode {
			entries, err := os.ReadDir(versionsDirectory)
			if err != nil {
				errorMsg(fmt.Sprintf("无法读取版本目录: %v", err))
			}
			for _, entry := range entries {
				path := filepath.Join(versionsDirectory, entry.Name())
				if entry.IsDir() && path != currentVersionDirectory {
					if err := os.RemoveAll(path); err != nil {
						errorMsg(fmt.Sprintf("无法删除旧版本目录 %s: %v", path, err))
					}
				}
			}
		} else {
			info(fmt.Sprintf("[DEBUG MODE] 模拟清理旧版本目录 %s", color.CyanString(versionsDirectory)))
		}
	}

	// 解析命令行参数并启动游戏
	if len(args) == 1 || (len(args) == 2 && args[1] == "-dbgcl") {
		if debugMode {
			info("[DEBUG MODE] 模拟首次运行完成，退出")
			os.Exit(0)
		}
		if runtime.GOOS == "windows" {
			if err := exec.Command("cmd", "/c", "start", "https://synt2x.xyz/games").Run(); err != nil {
				errorMsg(fmt.Sprintf("无法打开网站: %v", err))
			}
		} else {
			if err := exec.Command("xdg-open", "https://synt2x.xyz/games").Run(); err != nil {
				errorMsg(fmt.Sprintf("无法打开网站: %v", err))
			}
		}
		os.Exit(0)
	}

	// 启动客户端
	customWine := "wine"
	if runtime.GOOS != "windows" && !debugMode {
		winePathFile := filepath.Join(installationDirectory, "winepath.txt")
		if data, err := os.ReadFile(winePathFile); err == nil {
			customWine = strings.TrimSpace(string(data))
			info(fmt.Sprintf("使用自定义 wine 二进制文件: %s", color.CyanString(customWine)))
		} else {
			info("未指定自定义 wine 二进制文件，使用默认 wine 命令")
			info(fmt.Sprintf("如果您想使用自定义 wine 二进制文件，请在 %s 创建一个包含 wine 二进制路径的文件", winePathFile))
		}
	}

	// 默认使用 2014 客户端以提高低版本 Windows 兼容性
	clientExecutablePath := filepath.Join(currentVersionDirectory, "Client2014", "SyntaxPlayerBeta.exe")
	switch clientYear {
	case "2012":
		clientExecutablePath = filepath.Join(currentVersionDirectory, "Client2012", "SyntaxPlayerBeta.exe")
	case "2014":
		clientExecutablePath = filepath.Join(currentVersionDirectory, "Client2014", "SyntaxPlayerBeta.exe")
	case "2015":
		clientExecutablePath = filepath.Join(currentVersionDirectory, "Client2015", "SyntaxPlayerBeta.exe")
	case "2016":
		clientExecutablePath = filepath.Join(currentVersionDirectory, "Client2016", "SyntaxPlayerBeta.exe")
	case "2018":
		clientExecutablePath = filepath.Join(currentVersionDirectory, "Client2018", "SyntaxPlayerBeta.exe")
	case "2020":
		clientExecutablePath = filepath.Join(currentVersionDirectory, "Client2020", "SyntaxPlayerBeta.exe")
	case "2021":
		clientExecutablePath = filepath.Join(currentVersionDirectory, "Client2021", "SyntaxPlayerBeta.exe")
	case "2022":
		clientExecutablePath = filepath.Join(currentVersionDirectory, "Client2022", "SyntaxPlayerBeta.exe")
	}

	if !debugMode {
		if _, err := os.Stat(clientExecutablePath); os.IsNotExist(err) {
			if err := os.Remove(appSettingsPath); err != nil {
				errorMsg(fmt.Sprintf("无法删除 AppSettings.xml: %v", err))
			}
			errorMsg("无法运行 SyntaxPlayerBeta.exe，您的防病毒软件是否删除了它？引导程序将在下次启动时尝试重新下载客户端。")
			time.Sleep(20 * time.Second)
			os.Exit(0)
		}
	} else {
		info(fmt.Sprintf("[DEBUG MODE] 模拟检查客户端 %s 是否存在", color.CyanString(clientExecutablePath)))
	}

	if launchMode == "play" {
		info("正在启动 SYNTAX")
		var cmd *exec.Cmd
		if debugMode {
			info(fmt.Sprintf("[DEBUG MODE] 模拟启动 %s --play --authenticationUrl https://%s/Login/Negotiate.ashx --authenticationTicket %s --joinScriptUrl %s",
				color.CyanString(clientExecutablePath), baseURL, authenticationTicket, joinScript))
			os.Exit(0)
		}
		if runtime.GOOS == "windows" {
			cmd = exec.Command(clientExecutablePath, "--play", "--authenticationUrl", fmt.Sprintf("https://%s/Login/Negotiate.ashx", baseURL), "--authenticationTicket", authenticationTicket, "--joinScriptUrl", joinScript)
			if err := cmd.Start(); err != nil {
				errorMsg(fmt.Sprintf("无法启动 SYNTAX: %v", err))
			}
			time.Sleep(5 * time.Second)
		} else {
			cmd = exec.Command(customWine, clientExecutablePath, "--play", "--authenticationUrl", fmt.Sprintf("https://%s/Login/Negotiate.ashx", baseURL), "--authenticationTicket", authenticationTicket, "--joinScriptUrl", joinScript)
			if err := cmd.Run(); err != nil {
				errorMsg(fmt.Sprintf("通过 wine 启动 SYNTAX 失败: %v", err))
			}
			time.Sleep(1 * time.Second)
		}
		os.Exit(0)
	} else {
		errorMsg("未知的启动模式，正在退出。")
		time.Sleep(10 * time.Second)
		os.Exit(0)
	}
}