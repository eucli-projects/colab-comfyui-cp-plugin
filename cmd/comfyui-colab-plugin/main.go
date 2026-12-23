package main

import (
	"colab-comfyui-cp-plugin/internal/pluginhost"
	comfyuicolab "colab-comfyui-cp-plugin/plugins/comfyui-colab"
)

func main() {
	pluginhost.Run(comfyuicolab.PluginType, comfyuicolab.Factory)
}
