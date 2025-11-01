package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"fmt"
	"strings"
)

const (
	defaultPlaybackPort = "8080"
	defaultContentRoot  = "/app/output" 
	indexPageTemplate   = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>HLS Player</title>
    <script src="https://cdn.jsdelivr.net/npm/hls.js@latest"></script>
    <style>
        body { font-family: sans-serif; margin: 20px; background-color: #f0f0f0; }
        .container { max-width: 900px; margin: 0 auto; background-color: #fff; padding: 20px; border-radius: 8px; box-shadow: 0 2px 4px rgba(0,0,0,0.1); }
        h1 { text-align: center; color: #333; }
        .video-wrapper { text-align: center; margin-bottom: 20px; }
        video { width: 100%; max-width: 800px; border: 1px solid #ddd; background-color: #000; }
        .video-list { list-style: none; padding: 0; }
        .video-list li { background-color: #e9e9e9; margin-bottom: 10px; padding: 10px; border-radius: 4px; display: flex; justify-content: space-between; align-items: center; }
        .video-list li a { text-decoration: none; color: #007bff; font-weight: bold; }
        .video-list li a:hover { text-decoration: underline; }
    </style>
</head>
<body>
    <div class="container">
        <h1>HLS Playback Samples</h1>
        <div class="video-wrapper">
            <video id="video" controls></video>
        </div>
        <h2>Available Videos:</h2>
        <ul id="video-list" class="video-list">
            
</ul>
    </div>

    <script>
        const video = document.getElementById('video');
        const videoList = document.getElementById('video-list');
        const contentRoot = '/hls/'; 

        async function fetchVideoList() {
            try {
                const response = await fetch('/list-videos');
                const videos = await response.json();
                
                videoList.innerHTML = ''; 
                if (videos.length === 0) {
                    videoList.innerHTML = '<li>No HLS videos found. Transcode some videos first!</li>';
                    return;
                }

                videos.forEach(videoName => {
                    const listItem = document.createElement('li');
                    const link = document.createElement('a');
                    link.href = '#';
                    link.textContent = videoName;
                    link.onclick = (e) => {
                        e.preventDefault();
                        // 再生URLは master.m3u8 を指定
                        playVideo(contentRoot + videoName + '/master.m3u8');
                    };
                    listItem.appendChild(link);
                    videoList.appendChild(listItem);
                });
                
                // 最初の動画を自動再生（あれば）
                if (videos.length > 0) {
                     playVideo(contentRoot + videos[0] + '/master.m3u8');
                }

            } catch (error) {
                console.error('Error fetching video list:', error);
                videoList.innerHTML = '<li>Error loading video list.</li>';
            }
        }

        function playVideo(url) {
            console.log('Attempting to play:', url);
            if (Hls.isSupported()) {
                const hls = new Hls();
                hls.loadSource(url);
                hls.attachMedia(video);
                hls.on(Hls.Events.MANIFEST_PARSED, function() {
                    video.play();
                });
            } else if (video.canPlayType('application/vnd.apple.mpegurl')) {
                video.src = url;
                video.addEventListener('loadedmetadata', function() {
                    video.play();
                });
            } else {
                alert('Your browser does not support HLS playback.');
            }
        }

        fetchVideoList(); 
    </script>
</body>
</html>`
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPlaybackPort
	}
	contentRoot := os.Getenv("CONTENT_ROOT")
	if contentRoot == "" {
		contentRoot = defaultContentRoot
	}

	// HLSコンテンツを静的に配信するハンドラ: /hls/ 以下のリクエストを contentRoot にマッピング
	http.Handle("/hls/", http.StripPrefix("/hls/", http.FileServer(http.Dir(contentRoot))))

	// 動画リストをJSONで返すAPIエンドポイント
	http.HandleFunc("/list-videos", func(w http.ResponseWriter, r *http.Request) {
		videos, err := listHLSVideos(contentRoot)
		if err != nil {
			log.Printf("Error listing videos: %v", err)
			http.Error(w, "Failed to list videos", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		// JSONの配列として出力
		jsonOutput := "[\"" + strings.Join(videos, "\",\"") + "\"]"
		if len(videos) == 0 {
			jsonOutput = "[]"
		}
		fmt.Fprintf(w, jsonOutput)
	})

	// プレイヤーページを配信するハンドラ
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, indexPageTemplate)
	})

	log.Printf("🚀 HLS Playback server starting on :%s", port)
	log.Printf("Access the player at http://localhost:%s", port)
	log.Fatal(http.ListenAndServe(":"+port, nil))
}

// contentRoot内のサブディレクトリ名をリストアップ（HLS動画の名前と仮定）
func listHLSVideos(contentRoot string) ([]string, error) {
	var videos []string
	entries, err := os.ReadDir(contentRoot)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil 
		}
		return nil, fmt.Errorf("failed to read content root directory: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() {
			// 各動画ディレクトリ内にmaster.m3u8があるか確認
			masterPlaylistPath := filepath.Join(contentRoot, entry.Name(), "master.m3u8")
			if _, err := os.Stat(masterPlaylistPath); err == nil {
				videos = append(videos, entry.Name())
			} else if !os.IsNotExist(err) {
				log.Printf("Warning: Could not stat %s: %v", masterPlaylistPath, err)
			}
		}
	}
	return videos, nil
}