// AgentDesk：在本机用网页管理多个 project 的任务，AI 通过同一个地址领取和交付。
package main

import (
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/aaronwow/ai-agent-desk/store"
)

func main() {
	home, _ := os.UserHomeDir()
	db := os.Getenv("AGENTDESK_DB")
	if db == "" {
		db = filepath.Join(home, ".agentdesk", "desk.sqlite3")
	}
	port := flag.Int("port", 8790, "端口，只在本机开放")
	flag.StringVar(&db, "db", db, "任务库文件")
	quiet := flag.Bool("no-open", false, "启动后不打开浏览器")
	backup := flag.String("backup", "", "把任务库备份到这个文件，然后退出")
	flag.Parse()
	if err := run(*port, db, *backup, !*quiet); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if *backup == "" && runtime.GOOS == "windows" {
			time.Sleep(8 * time.Second) // 双击启动时窗口会马上关掉，留时间看清原因
		}
		os.Exit(1)
	}
}

func run(port int, db, backup string, open bool) error {
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	url := "http://" + addr
	if backup == "" && running(url) {
		fmt.Println("AgentDesk 已经在运行：" + url)
		if open {
			browse(url)
		}
		return nil
	}
	s, err := store.Open(db)
	if err != nil {
		return fmt.Errorf("打不开任务库 %s：%w", db, err)
	}
	defer s.Close()
	if backup != "" {
		if err := s.Backup(backup); err != nil {
			return err
		}
		fmt.Println("已备份到 " + backup)
		return nil
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("端口 %d 打不开，可能被别的程序占用，可以用 -port 换一个：%w", port, err)
	}
	fmt.Printf("AgentDesk 已启动：%s\n任务库：%s\n关掉这个窗口就会停止。\n", url, db)
	if open {
		browse(url)
	}
	server := &http.Server{Handler: newServer(s, port), ReadHeaderTimeout: 10 * time.Second}
	return server.Serve(l)
}

func running(url string) bool {
	c := http.Client{Timeout: time.Second}
	r, err := c.Get(url + "/ping")
	if err != nil {
		return false
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 64))
	return string(b) == "agentdesk"
}

func browse(url string) {
	name, args := "xdg-open", []string{url}
	switch runtime.GOOS {
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	case "darwin":
		name = "open"
	}
	if exec.Command(name, args...).Start() != nil {
		fmt.Println("浏览器没有自动打开，请手动打开 " + url)
	}
}
