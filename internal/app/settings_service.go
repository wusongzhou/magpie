package app

import (
	"sync"

	"magpie/internal/core/config"
)

type SettingsService struct {
	mu      sync.RWMutex
	cfg     config.Config
	cfgPath string
}

func NewSettingsService(cfg config.Config, cfgPath string) *SettingsService {
	return &SettingsService{
		cfg:     cfg,
		cfgPath: cfgPath,
	}
}

func (s *SettingsService) GetConfig() config.Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *SettingsService) UpdateConfig(next config.Config) (config.Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := config.Save(s.cfgPath, next); err != nil {
		return s.cfg, err
	}
	loaded, _, err := config.LoadOrCreate(filepathDir(s.cfgPath))
	if err == nil {
		s.cfg = loaded
	} else {
		s.cfg = next
	}
	return s.cfg, nil
}

func filepathDir(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			return p[:i]
		}
	}
	return "."
}
