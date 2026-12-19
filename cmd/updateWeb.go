package cmd

import (
	"fmt"
	"github.com/spf13/cobra"
	"os"
	"os/exec"
)

// updateWebCmd 使用安装时验证并保存的脚本更新管理端和二开内核。
var updateWebCmd = &cobra.Command{
	Use:   "updateWeb",
	Short: "通过一键安装脚本更新二开管理程序及内核",
	RunE: func(cmd *cobra.Command, args []string) error {
		const installer = "/usr/local/lib/trojan-web/install.sh"
		if _, err := os.Stat(installer); err != nil {
			return fmt.Errorf("尚未安装一键更新脚本，请运行仓库 install.sh；参考 https://github.com/StevenYangCoder/trojan-web/blob/dev/docs/installation.md")
		}
		command := exec.Command("bash", installer, "update")
		command.Stdin, command.Stdout, command.Stderr = cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr()
		if err := command.Run(); err != nil {
			return fmt.Errorf("一键更新失败：%w", err)
		}
		return nil
	},
}

// init 注册管理程序更新命令。
func init() { rootCmd.AddCommand(updateWebCmd) }
