package api

import (
	"sync"
	"time"

	"ufiweb/internal/netcfg"
)

var (
	cacheMu      sync.Mutex
	modemCache   netcfg.ModemStatus
	modemCacheAt time.Time
	wifiCache    netcfg.WifiStatus
	wifiCacheAt  time.Time
	quotaCache   map[string]any
	quotaCacheAt time.Time
)

func cachedModem() netcfg.ModemStatus {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if time.Since(modemCacheAt) < 30*time.Second {
		return modemCache
	}
	modemCache = netcfg.Modem()
	modemCacheAt = time.Now()
	return modemCache
}

func cachedWifi() netcfg.WifiStatus {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if time.Since(wifiCacheAt) < 10*time.Second {
		return wifiCache
	}
	wifiCache = netcfg.Status()
	wifiCacheAt = time.Now()
	return wifiCache
}

func cachedQuota() map[string]any {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if time.Since(quotaCacheAt) < 30*time.Second && quotaCache != nil {
		return quotaCache
	}
	quotaCache = quotaInfo()
	quotaCacheAt = time.Now()
	return quotaCache
}
