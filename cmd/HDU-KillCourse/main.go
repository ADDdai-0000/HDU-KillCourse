package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/cr4n5/HDU-KillCourse/config"
	"github.com/cr4n5/HDU-KillCourse/log"
	"github.com/cr4n5/HDU-KillCourse/pkg/course"
	"github.com/cr4n5/HDU-KillCourse/pkg/login"
	"github.com/cr4n5/HDU-KillCourse/pkg/web"
	"github.com/cr4n5/HDU-KillCourse/vars"
)

// 程序结束信号
var channel = make(chan string)

func main() {
	// 用于结束程序
	defer func() {
		fmt.Println("按回车退出。")
		fmt.Scanln()
	}()
	ctx := context.Background()

	vars.ShowPortal()

	cfg, err := config.Unlock()
	if err != nil {
		log.Error(err)
		return
	}
	var choice string
	fmt.Print("输入 E 编辑本机配置，输入 P 更换本地口令并退出，按回车跳过编辑：")
	fmt.Scanln(&choice)
	if choice == "P" || choice == "p" {
		if err = cfg.ChangePassphrase(); err != nil {
			log.Error(err)
			return
		}
		fmt.Println("已用新口令重新加密本地配置。")
		return
	}
	if choice == "E" || choice == "e" {
		if err = web.Edit(cfg); err != nil {
			log.Error(err)
			return
		}
	} else if choice != "" {
		return
	}
	if err = cfg.Validate(); err != nil {
		log.Error(err)
		return
	}
	for _, name := range cfg.Course.Keys() {
		op, _ := cfg.Course.Get(name)
		action := "选课"
		if op == "0" {
			action = "退课"
		}
		if cfg.WaitCourse.Enabled == "1" {
			if op == "0" {
				action = "跳过"
			} else {
				action = "蹲课"
			}
		}
		fmt.Printf("%s  %q\n", action, name)
	}
	fmt.Print("输入 Y 确认登录并执行配置中的选退课操作，其他输入退出：")
	choice = ""
	fmt.Scanln(&choice)
	if choice != "Y" && choice != "y" {
		return
	}

	// 登录
	log.Info("开始登录...")
	c, err := login.Login(cfg)
	if err != nil {
		log.Error("登录失败...")
		return
	}
	log.Info("登录成功...")

	// 获取课程信息
	log.Info("开始获取课程信息...")
	courses, err := course.GetCourse(c, cfg)
	if err != nil {
		log.Error("获取课程信息失败: ", err)
		return
	}
	log.Info("获取课程信息成功...")

	cancelCtx, cancel := context.WithCancel(ctx)
	// 捕获终止信号
	stopChan := make(chan os.Signal, 1)
	signal.Notify(stopChan, syscall.SIGINT, syscall.SIGTERM)

	// 选退课
	if cfg.WaitCourse.Enabled == "1" {
		go course.WaitCourse(cancelCtx, channel, c, cfg, courses)
	} else {
		go course.KillCourse(cancelCtx, channel, c, cfg, courses)
	}

	select {
	case <-stopChan:
		log.Info("收到终止信号，正在退出...")
		cancel()
	case <-channel:
		log.Info("此程序已完成，正在退出...")
		cancel()
	}
}
