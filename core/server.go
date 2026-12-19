package core

import (
	"encoding/json"
	"fmt"
	"github.com/tidwall/pretty"
	"github.com/tidwall/sjson"
	"os"
)

var configPath = runtimePath("TROJAN_CONFIG", "/usr/local/etc/trojan/config.json")

// ServerConfig 结构体
type ServerConfig struct {
	Config
	SSl   ServerSSL `json:"ssl"`
	Tcp   ServerTCP `json:"tcp"`
	Mysql Mysql     `json:"mysql"`
}

// ServerSSL 结构体
type ServerSSL struct {
	SSL
	Key                string `json:"key"`
	KeyPassword        string `json:"key_password"`
	PreferServerCipher bool   `json:"prefer_server_cipher"`
	SessionTimeout     int    `json:"session_timeout"`
	PlainHttpResponse  string `json:"plain_http_response"`
	Dhparam            string `json:"dhparam"`
}

// ServerTCP 结构体
type ServerTCP struct {
	TCP
	PreferIPv4 bool `json:"prefer_ipv4"`
}

// Load 加载服务端配置文件
func Load(path string) []byte {
	if path == "" {
		path = configPath
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fmt.Println(err)
		return nil
	}
	return data
}

// Save 保存服务端配置文件
func Save(data []byte, path string) bool {
	if path == "" {
		path = configPath
	}
	serverConfigMu.Lock()
	defer serverConfigMu.Unlock()
	if err := writeServerConfig(pretty.Pretty(data), path); err != nil {
		fmt.Println(err)
		return false
	}
	return true
}

// GetConfig 获取config配置
func GetConfig() *ServerConfig {
	data := Load("")
	config := ServerConfig{}
	if err := json.Unmarshal(data, &config); err != nil {
		fmt.Println(err)
		return nil
	}
	return &config
}

// GetMysql 获取mysql连接
func GetMysql() *Mysql {
	return &GetConfig().Mysql
}

// WriteMysql 写mysql配置
func WriteMysql(mysql *Mysql) bool {
	mysql.Enabled = true
	return patchServerConfig(map[string]interface{}{"mysql": mysql})
}

// WriteTls 写tls配置
func WriteTls(cert, key, domain string) bool {
	return patchServerConfig(map[string]interface{}{"ssl.cert": cert, "ssl.key": key, "ssl.sni": domain})
}

// WriteDomain 写域名
func WriteDomain(domain string) bool {
	return patchServerConfig(map[string]interface{}{"ssl.sni": domain})
}

// WritePassword 写密码
func WritePassword(pass []string) bool {
	return patchServerConfig(map[string]interface{}{"password": pass})
}

// WritePort 写trojan端口
func WritePort(port int) bool {
	return patchServerConfig(map[string]interface{}{"local_port": port})
}

// WriteLogLevel 写日志等级
func WriteLogLevel(level int) bool {
	return patchServerConfig(map[string]interface{}{"log_level": level})
}

// patchServerConfig 将原有配置修改与用户路由保存串行化，保留其他字段。
func patchServerConfig(fields map[string]interface{}) bool {
	serverConfigMu.Lock()
	defer serverConfigMu.Unlock()
	data := Load("")
	for path, value := range fields {
		var err error
		data, err = sjson.SetBytes(data, path, value)
		if err != nil {
			fmt.Println(err)
			return false
		}
	}
	if err := writeServerConfig(pretty.Pretty(data), configPath); err != nil {
		fmt.Println(err)
		return false
	}
	return true
}
