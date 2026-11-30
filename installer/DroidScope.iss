; Inno Setup script for DroidScope.
;
; Build the executable first:
;   wails build
;
; Then compile this script with Inno Setup 6:
;   iscc.exe installer\DroidScope.iss
;
; The result is installer\Output\DroidScope-0.3.0-Windows10-11-x64-Setup.exe.
;
; PrivilegesRequired=lowest installs per user, so no administrator prompt
; appears at any point. DroidScope needs no elevation to monitor, and the
; performance profiles use power plans, which standard users can change.

#define AppName "DroidScope"
#define AppVersion "0.3.0"
#define AppPublisher "DroidScope"
#define AppExe "DroidScope.exe"

[Setup]
AppId={{8E4A1C7D-3B2F-4A55-9C1E-7D6B2F0A4C11}
AppName={#AppName}
AppVersion={#AppVersion}
AppVerName={#AppName} {#AppVersion}
AppPublisher={#AppPublisher}
DefaultDirName={localappdata}\{#AppName}
DefaultGroupName={#AppName}
DisableProgramGroupPage=yes
OutputDir=Output
; The file name states exactly what the build supports: Windows 10 and 11, x64.
OutputBaseFilename={#AppName}-{#AppVersion}-Windows10-11-x64-Setup
Compression=lzma2
SolidCompression=yes
WizardStyle=modern
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
PrivilegesRequired=lowest
UninstallDisplayIcon={app}\{#AppExe}
; Windows 10 1809 (build 17763) is the oldest supported release; Windows 11 is
; covered by the same binary and by the same installer.
MinVersion=10.0.17763

[Languages]
; Inno Setup 6 ships no Farsi translation, so the setup wizard stays in English.
; The application itself is bilingual once installed.
Name: "english"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"; Flags: unchecked

[Files]
Source: "..\build\bin\{#AppExe}"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\{#AppName}"; Filename: "{app}\{#AppExe}"
Name: "{group}\Uninstall {#AppName}"; Filename: "{uninstallexe}"
Name: "{autodesktop}\{#AppName}"; Filename: "{app}\{#AppExe}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#AppExe}"; Description: "{cm:LaunchProgram,{#StringChange(AppName, '&', '&&')}}"; Flags: nowait postinstall skipifsilent

[UninstallDelete]
; The database lives in the same per-user folder, so it is removed with the app.
; A user who wants to keep their history should copy droidscope.db out first.
Type: filesandordirs; Name: "{localappdata}\{#AppName}"

[Code]
// WebView2 is the only runtime dependency. Browsing to the Microsoft page is
// offered rather than requiring a download during setup.
function WebView2Installed(): Boolean;
var
  Version: String;
begin
  Result :=
    RegQueryStringValue(HKLM, 'SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}', 'pv', Version) or
    RegQueryStringValue(HKCU, 'SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}', 'pv', Version);
end;

function InitializeSetup(): Boolean;
begin
  Result := True;
  if not WebView2Installed() then
  begin
    if MsgBox('DroidScope needs the Microsoft Edge WebView2 runtime, which was not detected.' + #13#10 + #13#10 +
              'It ships with Windows 11 and with current Windows 10 updates. Installation can continue, but DroidScope will not start until the runtime is present.' + #13#10 + #13#10 +
              'Continue anyway?', mbConfirmation, MB_YESNO) = IDNO then
      Result := False;
  end;
end;
