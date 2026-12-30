@echo off
REM 开发期启动：先运行 build.sh 产出 exe，再执行本脚本。
cd /d %~dp0..
dist\aria-ng-desktop.exe
