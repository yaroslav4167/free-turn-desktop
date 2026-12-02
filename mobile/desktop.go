package mobile

import (
	"errors"
	"fmt"
	"net"

	amtun "github.com/amnezia-vpn/amneziawg-go/v3/tun"
	"github.com/samosvalishe/free-turn-proxy/internal/tunnel"
)

// StartTunnelDevice owns tunDev on both success and failure. Desktop creates a
// native TUN and captures the original physical route before calling this API.
func StartTunnelDevice(configJSON string, tunDev amtun.Device, routeCallback func(net.IP)) error {
	mu.Lock()
	defer mu.Unlock()
	owned := true
	defer func() {
		if owned {
			tunDev.Close()
		}
	}()
	if current.Load() != nil {
		return errors.New("already running")
	}
	waitFinishingLocked()
	cfg, err := parseStartConfig([]byte(configJSON), true)
	if err != nil {
		return err
	}
	logger := &sinkLogger{debug: cfg.Log.Debug, buf: sharedLogBuf}
	parts, tunCfg, err := buildTunnel(cfg, logger)
	if err != nil {
		return err
	}
	backend, ok := parts.backend.(tunnel.DeviceBackend)
	if !ok {
		parts.close()
		return fmt.Errorf("tunnel backend %T does not support native devices", parts.backend)
	}
	owned = false
	if err := backend.UpWithDevice(tunCfg, tunDev); err != nil {
		parts.close()
		return err
	}
	return finishStart(cfg, logger, parts, routeCallback)
}
