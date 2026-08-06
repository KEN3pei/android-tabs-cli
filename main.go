package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const (
	adbForwardPort  = "tcp:9222"
	adbForwardDest  = "localabstract:chrome_devtools_remote"
	devToolsListURL = "http://localhost:9222/json/list"
)

type Tab struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
	Type  string `json:"type"`
}

type cdpMessage struct {
	ID     int            `json:"id"`
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "list":
		if err := cmdList(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "close":
		ids := parseCloseFlags(os.Args[2:])
		if len(ids) == 0 {
			fmt.Fprintf(os.Stderr, "Error: --ids フラグが必要です（例: --ids abc123,def456）\n")
			os.Exit(1)
		}
		if err := cmdClose(ids); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "Error: 不明なサブコマンド: %s\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "使い方:")
	fmt.Fprintln(os.Stderr, "  android-tabs list                    # タブ一覧をJSON出力")
	fmt.Fprintln(os.Stderr, "  android-tabs close --ids id1,id2     # 指定IDのタブを閉じる")
}

func cmdList() error {
	if err := adbForward(); err != nil {
		return err
	}

	tabs, err := fetchTabs()
	if err != nil {
		return err
	}

	// 出力にはWebSocketDebuggerUrlを含めない
	type outTab struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		URL   string `json:"url"`
	}
	out := make([]outTab, len(tabs))
	for i, t := range tabs {
		out[i] = outTab{ID: t.ID, Title: t.Title, URL: t.URL}
	}

	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("JSON変換失敗: %w", err)
	}

	fmt.Println(string(b))
	return nil
}

const browserWSURL = "ws://localhost:9222/devtools/browser"

func cmdClose(ids []string) error {
	if err := adbForward(); err != nil {
		return err
	}

	dialer := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
	conn, _, err := dialer.Dial(browserWSURL, nil)
	if err != nil {
		return fmt.Errorf("ブラウザWebSocket接続失敗: %w", err)
	}
	defer conn.Close()

	var failed []string
	closed := 0

	for i, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}

		msg := cdpMessage{
			ID:     i + 1,
			Method: "Target.closeTarget",
			Params: map[string]any{"targetId": id},
		}
		if err := conn.WriteJSON(msg); err != nil {
			failed = append(failed, id)
			fmt.Fprintf(os.Stderr, "タブ %s の送信失敗: %v\n", id, err)
			continue
		}

		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		var result map[string]any
		if err := conn.ReadJSON(&result); err != nil {
			failed = append(failed, id)
			fmt.Fprintf(os.Stderr, "タブ %s のレスポンス取得失敗: %v\n", id, err)
			continue
		}

		if r, ok := result["result"].(map[string]any); ok {
			if success, _ := r["success"].(bool); success {
				closed++
				continue
			}
		}
		failed = append(failed, id)
		fmt.Fprintf(os.Stderr, "タブ %s を閉じられませんでした: %v\n", id, result)
	}

	if len(failed) > 0 {
		return fmt.Errorf("以下のタブを閉じられませんでした: %s", strings.Join(failed, ", "))
	}

	fmt.Fprintf(os.Stderr, "%d件のタブを閉じました\n", closed)
	return nil
}

func adbForward() error {
	if _, err := exec.LookPath("adb"); err != nil {
		return fmt.Errorf("adbが見つかりません。以下でインストールしてください:\n  brew install android-platform-tools")
	}

	cmd := exec.Command("adb", "forward", adbForwardPort, adbForwardDest)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "no devices") || strings.Contains(msg, "device not found") || msg == "" {
			return fmt.Errorf("Androidデバイスが見つかりません。USBを接続するか、adb connect <device-ip> を実行してください")
		}
		return fmt.Errorf("adb forward 失敗: %s", msg)
	}
	return nil
}

func fetchTabs() ([]Tab, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(devToolsListURL)
	if err != nil {
		return nil, fmt.Errorf("タブ一覧の取得失敗（Chrome DevTools Protocolに接続できません）: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("レスポンス読み取り失敗: %w", err)
	}

	var rawTabs []Tab
	if err := json.Unmarshal(body, &rawTabs); err != nil {
		return nil, fmt.Errorf("JSONパース失敗: %w", err)
	}

	// Service Worker・バックグラウンドページを除外（typeが空はWebページとして扱う）
	var tabs []Tab
	for _, t := range rawTabs {
		if t.Type == "background_page" || t.Type == "service_worker" {
			continue
		}
		tabs = append(tabs, t)
	}

	return tabs, nil
}

func parseCloseFlags(args []string) []string {
	for i, arg := range args {
		if arg == "--ids" && i+1 < len(args) {
			return strings.Split(args[i+1], ",")
		}
		if v, ok := strings.CutPrefix(arg, "--ids="); ok {
			return strings.Split(v, ",")
		}
	}
	return nil
}
