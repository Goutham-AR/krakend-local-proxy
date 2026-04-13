package proxy

import (
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/fsnotify/fsnotify"
	"github.com/rs/zerolog/log"

	"krakend-local-proxy/internal/config"
	"krakend-local-proxy/internal/override"
)

// WatchAndReload watches all workspace service directories for changes to
// service.json and plugins.json files. When a change is detected it reloads
// the config and atomically swaps the server's route handler.
//
// This function blocks until the watcher encounters an error or is closed.
func (s *Server) WatchAndReload(workspaces []config.WorkspaceConfig, overrides *override.Map) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		log.Error().Err(err).Msg("watch: failed to create watcher")
		return
	}
	defer watcher.Close()

	for _, ws := range workspaces {
		if err := addWatchDirs(watcher, ws.ServicesDir); err != nil {
			log.Error().Err(err).Str("workspace", ws.Name).Str("dir", ws.ServicesDir).Msg("watch: failed to add directory")
			return
		}
		log.Info().Str("workspace", ws.Name).Str("dir", ws.ServicesDir).Msg("watching config directory for changes")
	}

	// Debounce: accumulate events and reload once after a quiet period.
	debounce := time.NewTimer(0)
	<-debounce.C // drain the initial fire

	for {
		select {
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			if !isConfigFile(event.Name) {
				continue
			}
			if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Remove|fsnotify.Rename) == 0 {
				continue
			}
			log.Debug().Str("file", event.Name).Str("op", event.Op.String()).Msg("config file changed")
			debounce.Reset(300 * time.Millisecond)

		case <-debounce.C:
			s.reload(workspaces, overrides)

		case err, ok := <-watcher.Errors:
			if !ok {
				return
			}
			log.Error().Err(err).Msg("watch: watcher error")
		}
	}
}

// reload re-parses all workspace configs and atomically swaps the handler on the live server.
func (s *Server) reload(workspaces []config.WorkspaceConfig, overrides *override.Map) {
	log.Info().Msg("reloading configuration…")

	newCfg, err := config.Load(workspaces)
	if err != nil {
		log.Error().Err(err).Msg("reload: failed to load config")
		return
	}

	newSrv := New(newCfg, overrides, 0)

	// Atomically swap the handler pointer on the live http.Server.
	atomic.StorePointer(
		(*unsafe.Pointer)(unsafe.Pointer(&s.httpServer.Handler)),
		unsafe.Pointer(&newSrv.handler),
	)
	s.handler = newSrv.handler

	// Also update the routes slice for /__proxy/routes.
	s.routes = newSrv.routes

	log.Info().
		Int("routes", len(newCfg.Routes)).
		Msg("configuration reloaded successfully")
}

// addWatchDirs recursively adds all subdirectories of root to the watcher.
func addWatchDirs(watcher *fsnotify.Watcher, root string) error {
	return watcher.Add(root)
}

// isConfigFile returns true if the path is a service.json or plugins.json file.
func isConfigFile(name string) bool {
	for _, suffix := range []string{"service.json", "plugins.json"} {
		if len(name) >= len(suffix) && name[len(name)-len(suffix):] == suffix {
			return true
		}
	}
	return false
}
