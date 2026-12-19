; EE Generation Helper: Windows installer (Inno Setup 6). Built by .github/workflows/build.yml.
; Installs for the current user only (no administrator rights), into %LOCALAPPDATA%\Programs.
; Expects: build\ee-gen-helper.exe, build\fet\ (FET's Windows files, with fet-cl.exe), build\NOTICE.txt, build\FET-COPYING.txt.
; Version and FET version come from the command line: iscc /DAppVersion=1.0.0 /DFetVersion=7.14.0 installer.iss

#ifndef AppVersion
  #define AppVersion "0.0.0"
#endif
#ifndef FetVersion
  #define FetVersion "unknown"
#endif

[Setup]
AppId={{6F2D8E2A-3C1B-4E7A-9B5D-EE96C2A1F097}
AppName=EE Generation Helper
AppVersion={#AppVersion}
AppVerName=EE Generation Helper {#AppVersion}
AppPublisher=Enduring Education
AppPublisherURL=https://enduringeducation.org
DefaultDirName={localappdata}\Programs\EE Generation Helper
DefaultGroupName=EE Generation Helper
DisableProgramGroupPage=yes
DisableDirPage=yes
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir=..\..\dist
OutputBaseFilename=EE-Generation-Helper-Windows-Setup
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
UninstallDisplayName=EE Generation Helper
UninstallDisplayIcon={app}\ee-gen-helper.exe
LicenseFile=..\..\build\NOTICE.txt
CloseApplications=no

[Messages]
WelcomeLabel2=This installs the EE Generation Helper ({#AppVersion}) with FET {#FetVersion}.%n%nIt lets your school's timetables be made by FET on this computer whenever someone presses Generate on enduringeducation.org. It runs quietly in the background while you are signed in.%n%nAt the end you will connect it to your school: a code appears and the website opens for an administrator to approve it.

[Files]
Source: "..\..\build\ee-gen-helper.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\build\fet\*"; DestDir: "{app}\fet"; Flags: ignoreversion recursesubdirs createallsubdirs
Source: "..\..\build\NOTICE.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\build\FET-COPYING.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\EE Generation Helper"; Filename: "{app}\ee-gen-helper.exe"; Comment: "Connect this computer, or see whether it is connected"
Name: "{group}\Uninstall EE Generation Helper"; Filename: "{uninstallexe}"

[Registry]
; Start the background work when this user signs in to Windows.
Root: HKCU; Subkey: "Software\Microsoft\Windows\CurrentVersion\Run"; ValueType: string; ValueName: "EE Generation Helper"; ValueData: """{app}\ee-gen-helper.exe"" run"; Flags: uninsdeletevalue

[Run]
Filename: "{app}\ee-gen-helper.exe"; Parameters: "setup"; Description: "Connect this computer to my school now"; Flags: postinstall nowait skipifsilent

[UninstallRun]
; Tell the website this computer is leaving, delete its key, then stop the background work.
Filename: "{app}\ee-gen-helper.exe"; Parameters: "uninstall"; Flags: runhidden waituntilterminated; RunOnceId: "Disconnect"
Filename: "{sys}\taskkill.exe"; Parameters: "/F /IM ee-gen-helper.exe"; Flags: runhidden waituntilterminated; RunOnceId: "Stop"

[UninstallDelete]
Type: filesandordirs; Name: "{localappdata}\EE Generation Helper"

[Code]
// Before installing over an older version, stop the running helper so its file can be replaced.
procedure CurStepChanged(CurStep: TSetupStep);
var
  ResultCode: Integer;
begin
  if CurStep = ssInstall then
    Exec(ExpandConstant('{sys}\taskkill.exe'), '/F /IM ee-gen-helper.exe', '', SW_HIDE, ewWaitUntilTerminated, ResultCode);
end;
