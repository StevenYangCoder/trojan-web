package trojan

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"trojan/core"
	"trojan/util"
)

// ControlMenu Trojan控制菜单
func ControlMenu() {
	fmt.Println()
	menu := []string{"启动trojan-go", "停止trojan-go", "重启trojan-go", "查看trojan-go状态", "查看trojan-go日志", "修改trojan-go端口"}
	switch util.LoopInput("请选择: ", menu, true) {
	case 1:
		Start()
	case 2:
		Stop()
	case 3:
		Restart()
	case 4:
		Status(true)
	case 5:
		go util.Log("trojan", 300)
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt, os.Kill)
		//阻塞
		<-c
	case 6:
		ChangePort()
	}
}

// Restart 重启trojan
func Restart() {
	util.OpenPort(core.GetConfig().LocalPort)
	util.SystemctlRestart("trojan")
}

// Start 启动trojan
func Start() {
	util.OpenPort(core.GetConfig().LocalPort)
	util.SystemctlStart("trojan")
}

// Stop 停止trojan
func Stop() {
	util.SystemctlStop("trojan")
}

// Status 获取trojan状态
func Status(isPrint bool) string {
	result := util.SystemctlStatus("trojan")
	if isPrint {
		fmt.Println(result)
	}
	return result
}

// UpTime Trojan运行时间
func UpTime() string {
	result := strings.TrimSpace(util.ExecCommandWithResult("ps -Ao etime,args|grep -v grep|grep /usr/local/etc/trojan/config.json"))
	resultSlice := strings.Split(result, " ")
	if len(resultSlice) > 0 {
		return resultSlice[0]
	}
	return ""
}

// ChangePort 修改trojan端口
func ChangePort() {
	config := core.GetConfig()
	oldPort := config.LocalPort
	randomPort := util.RandomPort()
	fmt.Println("当前trojan端口: " + util.Green(strconv.Itoa(oldPort)))
	newPortStr := util.Input(fmt.Sprintf("请输入新的trojan端口(若要使用随机端口%s直接回车即可): ", util.Blue(strconv.Itoa(randomPort))), strconv.Itoa(randomPort))
	newPort, err := strconv.Atoi(newPortStr)
	if err != nil {
		fmt.Println("修改端口失败: " + err.Error())
		return
	}
	if core.WritePort(newPort) {
		util.OpenPort(newPort)
		fmt.Println(util.Green("端口修改成功!"))
		Restart()
	} else {
		fmt.Println(util.Red("端口修改成功!"))
	}
}

// Version 查询当前管理的 trojan-go 内核版本。
func Version() string {
	output, err := exec.Command(core.CoreBinaryPath(), "-version").Output()
	if err != nil {
		return ""
	}
	result := strings.TrimSpace(string(output))
	if result == "" {
		return ""
	}
	firstLine := strings.Split(result, "\n")[0]
	fields := strings.Fields(firstLine)
	return fields[len(fields)-1]
}

// SwitchType 保留旧调用入口，但禁止切换或重新安装其他内核。
func SwitchType(_ string) error {
	return errors.New("内核固定为 trojan-go，不支持切换类型")
}

// Type 始终使用 trojan-go，忽略历史保存的其他内核类型。
func Type() string { return "trojan-go" }
