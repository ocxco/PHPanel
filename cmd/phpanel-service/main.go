package main

import (
	"flag"
	"log"
	"phpanel/internal/panel"
	"phpanel/internal/updater"
)

func main() {
	root := flag.String("root", "", "PHPanel data root")
	instance := flag.String("instance", "", "Instance ID")
	name := flag.String("name", "", "System service name")
	phpHost := flag.Bool("php-host", false, "Host a linked PHP runtime")
	owner := flag.String("owner", "", "Nginx instance ID")
	run := flag.String("run", "", "Nginx linkage token")
	applyUpdate := flag.Bool("apply-update", false, "Apply a verified PHPanel update")
	parentPID := flag.Int("parent-pid", 0, "Running PHPanel process ID")
	updateVersion := flag.String("update-version", "", "Target PHPanel version")
	updateMode := flag.String("update-mode", "", "Installed or portable")
	dataRoot := flag.String("data-root", "", "PHPanel data root")
	installDir := flag.String("install-dir", "", "PHPanel program directory")
	updateAsset := flag.String("update-asset", "", "Downloaded update file")
	updateName := flag.String("update-name", "", "Published update filename")
	updateSHA256 := flag.String("update-sha256", "", "Expected update SHA-256")
	flag.Parse()
	if *applyUpdate {
		err := updater.Apply(updater.ApplyRequest{ParentPID: *parentPID, Version: *updateVersion, Mode: *updateMode, Root: *dataRoot, InstallDir: *installDir, AssetPath: *updateAsset, AssetName: *updateName, SHA256: *updateSHA256})
		if err != nil {
			log.Fatal(err)
		}
		return
	}
	if *phpHost {
		if err := panel.RunLinkedPHPHost(*root, *instance, *owner, *run); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *root == "" || *instance == "" || *name == "" {
		log.Fatal("此程序由系统服务管理器或 PHPanel 后台托管调用，请从 PHPanel 注册系统服务")
	}
	if err := panel.RunSystemServiceHost(*root, *instance, *name); err != nil {
		log.Fatal(err)
	}
}
