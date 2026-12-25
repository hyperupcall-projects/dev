// Command catalog serves a directory of Markdown bookmarks as a website.
package main

import (
	"cmp"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"go.yaml.in/yaml/v3"
)

//go:embed data static templates
var embedded embed.FS

func main() {
	log.SetFlags(0)
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	content := flag.String("content", cmp.Or(os.Getenv("CATALOG_CONTENT_DIR"), filepath.Join(home, "Documents/Knowledge/Catalog")), "`directory` of the Markdown files")
	bind := flag.String("bind", "127.0.0.1", "`address` to listen on")
	port := flag.String("port", cmp.Or(os.Getenv("PORT"), "6006"), "`port` to listen on")
	dev := flag.String("dev", "", "read templates and static files from this source `directory` instead of the binary")
	configDir, err := os.UserConfigDir()
	if err != nil {
		log.Fatal(err)
	}
	settings := flag.String("settings", filepath.Join(configDir, "catalog/settings.json"), "`file` that the settings page saves to")
	flag.Parse()

	if err := run(*content, *bind, *port, *dev, *settings); err != nil {
		log.Fatal(err)
	}
}

func run(content, bind, port, dev, settingsFile string) error {
	content, err := filepath.Abs(content)
	if err != nil {
		return err
	}
	var assets fs.FS = embedded
	watched := []string{content}
	if dev != "" {
		assets = os.DirFS(dev)
		for _, dir := range []string{"data", "static", "templates"} {
			watched = append(watched, filepath.Join(dev, dir))
		}
	}

	load := func() (*Site, error) {
		data, err := fs.ReadFile(assets, "data/directory_order.yaml")
		if err != nil {
			return nil, err
		}
		var order []string
		if err := yaml.Unmarshal(data, &order); err != nil {
			return nil, fmt.Errorf("data/directory_order.yaml: %w", err)
		}
		return loadSite(content, order)
	}
	site, err := load()
	if err != nil {
		return err
	}
	server, err := newServer(assets, dev != "", "http://localhost:"+port, site, &SettingsStore{
		file:            settingsFile,
		defaultTodoFile: filepath.Join(content, "TODO.md"),
	})
	if err != nil {
		return err
	}
	handler, err := server.handler()
	if err != nil {
		return err
	}

	err = watch(watched, func() {
		start := time.Now()
		site, err := load()
		if err != nil {
			log.Printf("Reload failed; still serving the previous version: %v", err)
			return
		}
		server.setSite(site)
		log.Printf("Reloaded in %v", time.Since(start).Round(time.Millisecond))
	})
	if err != nil {
		return err
	}

	listener, err := net.Listen("tcp", net.JoinHostPort(bind, port))
	if err != nil {
		return err
	}
	log.Printf("Serving %s at http://localhost:%s", content, port)
	return (&http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}).Serve(listener)
}
