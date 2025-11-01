package main

import (
	"bytes"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/template"
	"time"
)

// トランスコード対象のディレクトリパス
const (
	defaultInputPath  = "/app/input"
	defaultOutputPath = "/app/output"
)

// StreamProfile は各HLSストリームの解像度とビットレートを定義します。
type StreamProfile struct {
	Resolution string // 例: "640x360"
	VideoBitrate string // 例: "800k"
	AudioBitrate string // 例: "96k"
	Bandwidth    int    // マスタープレイリスト用、約 VideoBitrate + AudioBitrate
}

// HLSマスタープレイリストのテンプレート
const masterPlaylistTemplate = `#EXTM3U
{{range .Streams}}#EXT-X-STREAM-INF:BANDWIDTH={{.Bandwidth}},RESOLUTION={{.Resolution}}
{{.Resolution}}/playlist.m3u8
{{end}}`

func main() {
	// コマンドライン引数から入力/出力パスを取得、またはデフォルト値を使用
	inputDir := defaultInputPath
	outputDir := defaultOutputPath

	if len(os.Args) > 1 {
		inputDir = os.Args[1]
	}
	if len(os.Args) > 2 {
		outputDir = os.Args[2]
	}

	log.Printf("Starting HLS Transcoding Batch (ABR Enabled).")
	log.Printf("Input Directory: %s", inputDir)
	log.Printf("Output Directory: %s", outputDir)

	// 入力ディレクトリの存在チェック
	if _, err := os.Stat(inputDir); os.IsNotExist(err) {
		log.Fatalf("Input directory not found: %s", inputDir)
	}

	// 出力ディレクトリの作成
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		log.Fatalf("Failed to create output directory: %v", err)
	}

	// 対象の動画ファイル拡張子
	validExtensions := map[string]bool{
		".mp4": true, ".mov": true, ".avi": true, ".mkv": true,
	}

	// 入力ディレクトリ内のファイルを走査
	err := filepath.Walk(inputDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// ファイルであり、かつ動画拡張子を持つ場合のみ処理
		if !info.IsDir() {
			ext := strings.ToLower(filepath.Ext(path))
			if validExtensions[ext] {
				log.Printf("🎥 Processing: %s", path)
				startTime := time.Now()
				err := transcodeToHLSABR(path, outputDir)
				if err != nil {
					log.Printf("🔴 Failed to transcode %s: %v", path, err)
				} else {
					log.Printf("✅ Successfully transcoded %s in %v", path, time.Since(startTime))
				}
			}
		}
		return nil
	})

	if err != nil {
		log.Fatalf("Error walking the input directory: %v", err)
	}

	log.Println("Batch process finished.")
}

// FFmpegを使用してHLS (ABR対応) へトランスコードする関数
func transcodeToHLSABR(inputPath, outputDir string) error {
	fileName := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
	baseOutputDir := filepath.Join(outputDir, fileName)

	// マスタープレイリスト用の情報を格納するスライス
	var profilesToRender []StreamProfile

	// 複数の解像度とビットレートのプロファイルを定義
	// ここでは例として3つのプロファイルを用意
	profiles := []StreamProfile{
		{Resolution: "426x240", VideoBitrate: "400k", AudioBitrate: "64k", Bandwidth: 464000}, // 240p
		{Resolution: "640x360", VideoBitrate: "800k", AudioBitrate: "96k", Bandwidth: 896000}, // 360p
		{Resolution: "854x480", VideoBitrate: "1200k", AudioBitrate: "128k", Bandwidth: 1328000}, // 480p
		// 必要に応じてさらに追加:
		// {Resolution: "1280x720", VideoBitrate: "2000k", AudioBitrate: "128k", Bandwidth: 2128000}, // 720p
		// {Resolution: "1920x1080", VideoBitrate: "4000k", AudioBitrate: "192k", Bandwidth: 4192000}, // 1080p
	}

	for _, profile := range profiles {
		// 各プロファイルごとの出力ディレクトリ
		currentOutputSegmentDir := filepath.Join(baseOutputDir, profile.Resolution)
		// 各プロファイルごとのローカルプレイリストファイル名
		currentPlaylistFile := filepath.Join(currentOutputSegmentDir, "playlist.m3u8")

		if err := os.MkdirAll(currentOutputSegmentDir, 0755); err != nil {
			return fmt.Errorf("failed to create HLS output directory for %s: %w", profile.Resolution, err)
		}

		// FFmpegコマンドの引数 (各プロファイル用)
		args := []string{
			"-i", inputPath,           // 入力ファイル
			"-codec:v", "libx264",     // ビデオコーデック
			"-profile:v", "main",      // H.264プロファイル
			"-level", "4.0",           // レベル
			"-preset", "slow",         // プリセット
			"-crf", "23",              // 画質 (固定品質モード)
			"-sc_threshold", "0",
			"-g", "48",                // キーフレーム間隔
			"-keyint_min", "48",
			"-hls_time", "10",         // セグメント時間 (秒)
			"-hls_list_size", "0",     // プレイリストに含めるセグメント数 (0で無制限、VOD向け)
			"-f", "hls",               // HLS形式で出力

			// 解像度、ビデオビットレート、オーディオビットレートの設定
			"-vf", fmt.Sprintf("scale=%s", profile.Resolution), // 解像度設定
			"-b:v", profile.VideoBitrate,                      // ビデオビットレート
			"-codec:a", "aac",                                 // オーディオコーデック
			"-b:a", profile.AudioBitrate,                      // オーディオビットレート
			currentPlaylistFile,                               // 各プロファイルのプレイリストファイル
		}

		cmd := exec.Command("ffmpeg", args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		log.Printf("Starting transcode for %s (Resolution: %s, Video: %s, Audio: %s)", inputPath, profile.Resolution, profile.VideoBitrate, profile.AudioBitrate)
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("ffmpeg command failed for %s (%s): %w", inputPath, profile.Resolution, err)
		}
		profilesToRender = append(profilesToRender, profile)
	}

	// マスタープレイリストを生成
	masterPlaylistPath := filepath.Join(baseOutputDir, "master.m3u8")
	err := generateMasterPlaylist(masterPlaylistPath, profilesToRender)
	if err != nil {
		return fmt.Errorf("failed to generate master playlist for %s: %w", inputPath, err)
	}

	return nil
}

// generateMasterPlaylist はHLSマスタープレイリストを生成します。
func generateMasterPlaylist(outputPath string, profiles []StreamProfile) error {
	tmpl, err := template.New("masterPlaylist").Parse(masterPlaylistTemplate)
	if err != nil {
		return fmt.Errorf("failed to parse master playlist template: %w", err)
	}

	var buf bytes.Buffer
	data := struct {
		Streams []StreamProfile
	}{
		Streams: profiles,
	}

	if err := tmpl.Execute(&buf, data); err != nil {
		return fmt.Errorf("failed to execute master playlist template: %w", err)
	}

	return os.WriteFile(outputPath, buf.Bytes(), 0644)
}