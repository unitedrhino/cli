package things

import (
	"gitee.com/unitedrhino/cli/cmd/shared"
	"github.com/spf13/cobra"
)

var scriptCmd = &cobra.Command{
	Use:                "script <subcommand>",
	Short:              "协议脚本管理",
	Long:               `协议脚本相关操作：模板与校验、脚本 CRUD、调试、批量导入导出及产品/设备绑定管理。`,
	DisableFlagParsing: true,
	RunE:               wrapOldCommandNoCtx(shared.CobraBridge{}.RunScript),
}

func init() {
	ThingsCmd.AddCommand(scriptCmd)
}
