# android-tabs

AndroidのChromeブラウザで開いているタブを取得・管理するCLIツール。

## 必要なもの

- **adb（Android Debug Bridge）**
  ```bash
  brew install android-platform-tools
  ```

- **Androidデバイスの設定**
  1. 設定 → 端末情報 → ビルド番号を7回タップして開発者オプションを有効化
  2. 設定 → 開発者オプション → **ワイヤレスデバッグ** をON（Android 11以降）
  3. 「専用コードによるペアリング」からペアリング：
     ```bash
     adb pair <表示されたIP>:<ポート>   # 6桁コードを入力
     adb connect <メイン画面のIP>:<ポート>
     ```

- **Chromeアプリをフォアグラウンドで起動しておくこと**
  バックグラウンドだとChrome DevTools Protocolに接続できない。

## インストール

```bash
# ビルド
cd ~/Apps/android-tabs
go build -o android-tabs .

# PATHに追加（~/.zshrc または ~/.bashrc に追記）
export PATH="$HOME/Apps/android-tabs:$PATH"
```

## コマンド

### `android-tabs list`

開いているタブ一覧をJSON形式で出力する。

```bash
android-tabs list
```

出力例：
```json
[
  {
    "id": "26097",
    "title": "Go言語入門 - Zenn",
    "url": "https://zenn.dev/..."
  },
  ...
]
```

adb forwardは自動で実行される。

### `android-tabs close --ids <ID,...>`

指定したIDのタブを閉じる。

```bash
# 1件閉じる
android-tabs close --ids 26097

# 複数件まとめて閉じる
android-tabs close --ids 26097,25637,25644
```

IDは `list` コマンドで取得したものを使う。

## Claude Code SKILLとの連携

`/android-tabs [保存先パス]` でSKILLを起動すると、以下のワークフローを自動実行する：

1. `android-tabs list` でタブ一覧取得
2. 技術系タブをAIがフィルタリング
3. 各URLの内容を取得・要約
4. 指定パスにMarkdownファイルとして保存
5. 確認後に技術系タブをまとめて閉じる

```bash
# 使用例
/android-tabs ~/Desktop/tabs-summary.md
/android-tabs ~/Documents/tabs/2026-08-06.md

# 保存先省略時は ~/chrome-tabs-YYYY-MM-DD.md に保存
/android-tabs
```

## 仕組み

```
adb forward tcp:9222 localabstract:chrome_devtools_remote
↓
localhost:9222 でChrome DevTools Protocolに接続
↓
/json/list でタブ一覧取得
ws://localhost:9222/devtools/browser でタブを閉じる
```

AndroidのChromeはUnix domain socket（`chrome_devtools_remote`）でDevToolsリクエストを待ち受けており、adb forwardでそれをPC側のTCPポートに転送することで操作できる。
