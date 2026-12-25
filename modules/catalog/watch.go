package main

import (
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

// watch calls onChange shortly after files in the given directories change.
// Hidden directories are ignored.
func watch(roots []string, onChange func()) error {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	for _, root := range roots {
		if err := watchTree(watcher, root); err != nil {
			watcher.Close()
			return err
		}
	}

	go func() {
		defer watcher.Close()
		// Saving a file or pulling a repository causes a burst of events.
		const quietPeriod = 200 * time.Millisecond
		timer := time.NewTimer(time.Hour)
		timer.Stop()
		for {
			select {
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if event.Op == fsnotify.Chmod || strings.HasPrefix(filepath.Base(event.Name), ".") {
					continue
				}
				if event.Has(fsnotify.Create) {
					if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
						if err := watchTree(watcher, event.Name); err != nil {
							log.Printf("watching %s: %v", event.Name, err)
						}
					}
				}
				timer.Reset(quietPeriod)
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				log.Printf("watching files: %v", err)
				timer.Reset(quietPeriod) // Events may have been dropped.
			case <-timer.C:
				onChange()
			}
		}
	}()
	return nil
}

func watchTree(watcher *fsnotify.Watcher, root string) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			return nil
		}
		if path != root && strings.HasPrefix(entry.Name(), ".") {
			return filepath.SkipDir
		}
		return watcher.Add(path)
	})
}
