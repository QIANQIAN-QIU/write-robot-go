#define MyAppName "写字机器人 Go版"
#define MyAppVersion "2.0.0"
#define MyAppPublisher "Write Robot"
#define MyAppExeName "WriteRobotGo.exe"
#define MyAppSource "D:\User\Documents\trae_projects\write_robot\go-wails\build\bin\WriteRobotGo.exe"

[Setup]
AppId={{8E5C7A21-4B3D-4F9A-9C12-7D6E5A3B1C04}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
DefaultDirName={localappdata}\Programs\WriteRobotGo
DefaultGroupName={#MyAppName}
DisableProgramGroupPage=yes
AllowNoIcons=yes
PrivilegesRequired=lowest
PrivilegesRequiredOverridesAllowed=dialog
OutputDir=D:\User\Documents\trae_projects\write_robot\go-wails\installer\output
OutputBaseFilename=WriteRobotGo_Setup
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
UninstallDisplayIcon={app}\{#MyAppExeName}
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible

[Languages]
Name: "chinese"; MessagesFile: "E:\Program Files (x86)\Inno Setup 6\Languages\chinese.isl"

[Tasks]
Name: "desktopicon"; Description: "创建桌面快捷方式"; GroupDescription: "附加图标："; Flags: unchecked

[Dirs]
Name: "{app}\font"; Flags: uninsneveruninstall

[Files]
Source: "{#MyAppSource}"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#MyAppExeName}"; Description: "立即运行 {#MyAppName}"; Flags: nowait postinstall skipifsilent
