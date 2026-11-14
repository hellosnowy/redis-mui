package redis

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"os"
	"time"

	"golang.org/x/crypto/ssh"
	"redis-mui/internal/model"
)

// SSHTunnel 封装 SSH 跳板机长连接与端口转发拨号能力
type SSHTunnel struct {
	// client 底层 SSH 客户端实例
	client *ssh.Client
}

// DialSSHTunnel 根据 SSH 配置建立跳板机连接，支持密码认证与 PEM 私钥文件认证（含口令解密）
func DialSSHTunnel(cfg model.SSHConfig) (*SSHTunnel, error) {
	var authMethods []ssh.AuthMethod

	if cfg.PrivateKeyPath != "" {
		keyBytes, err := os.ReadFile(cfg.PrivateKeyPath)
		if err != nil {
			return nil, fmt.Errorf("读取 SSH 私钥文件失败: %w", err)
		}
		var signer ssh.Signer
		if cfg.Passphrase != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase(keyBytes, []byte(cfg.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey(keyBytes)
		}
		if err != nil {
			return nil, fmt.Errorf("解析 SSH 私钥失败: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	}

	if cfg.Password != "" {
		authMethods = append(authMethods, ssh.Password(cfg.Password))
	}

	port := cfg.Port
	if port <= 0 {
		port = 22
	}
	sshAddr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", port))

	sshClientConfig := &ssh.ClientConfig{
		User:            cfg.Username,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         8 * time.Second,
	}

	sshClient, err := ssh.Dial("tcp", sshAddr, sshClientConfig)
	if err != nil {
		return nil, fmt.Errorf("连接 SSH 隧道 (%s) 失败: %w", sshAddr, err)
	}

	return &SSHTunnel{client: sshClient}, nil
}

// DialContext 通过已建立的 SSH 隧道向目标内网 Redis 地址发起 TCP 连接
func (t *SSHTunnel) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	if t == nil || t.client == nil {
		return nil, fmt.Errorf("SSH 隧道未初始化")
	}
	type dialResult struct {
		conn net.Conn
		err  error
	}
	ch := make(chan dialResult, 1)
	go func() {
		c, err := t.client.Dial(network, addr)
		ch <- dialResult{conn: c, err: err}
	}()

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case res := <-ch:
		return res.conn, res.err
	}
}

// Close 关闭底层 SSH 跳板机连接
func (t *SSHTunnel) Close() error {
	if t != nil && t.client != nil {
		return t.client.Close()
	}
	return nil
}

// BuildTLSConfig 根据连接配置构建 *tls.Config（支持自定义 CA、客户端双向证书及跳过校验）
func BuildTLSConfig(cfg model.TLSConfig, serverName string) (*tls.Config, error) {
	if !cfg.Enabled {
		return nil, nil
	}
	tlsCfg := &tls.Config{
		InsecureSkipVerify: cfg.InsecureSkipVerify,
		ServerName:         serverName,
		MinVersion:         tls.VersionTLS12,
	}

	if cfg.CACertPath != "" {
		caBytes, err := os.ReadFile(cfg.CACertPath)
		if err != nil {
			return nil, fmt.Errorf("读取 CA 证书失败: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(caBytes) {
			return nil, fmt.Errorf("解析 CA PEM 证书失败")
		}
		tlsCfg.RootCAs = pool
	}

	if cfg.CertPath != "" && cfg.KeyPath != "" {
		cert, err := tls.LoadX509KeyPair(cfg.CertPath, cfg.KeyPath)
		if err != nil {
			return nil, fmt.Errorf("加载客户端 TLS 证书与私钥失败: %w", err)
		}
		tlsCfg.Certificates = []tls.Certificate{cert}
	}

	return tlsCfg, nil
}
