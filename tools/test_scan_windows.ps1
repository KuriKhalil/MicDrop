# Pure event-correlation and update-retry tests: no Defender settings, scans, or EICAR files.
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
$tokens = $null
$parseErrors = $null
$scriptPath = Join-Path $PSScriptRoot 'scan_windows.ps1'
$ast = [Management.Automation.Language.Parser]::ParseFile($scriptPath, [ref]$tokens, [ref]$parseErrors)
if ($parseErrors.Count) { throw ($parseErrors | Out-String) }
$function = $ast.Find({ param($node)
    $node -is [Management.Automation.Language.FunctionDefinitionAst] -and
    $node.Name -eq 'Find-PositiveControlEvent'
}, $true)
if ($null -eq $function) { throw 'Positive-control event matcher was not found.' }
# Load just the matcher, so tests run without elevation and on non-Windows hosts.
Invoke-Expression $function.Extent.Text

$script:events = @()
function Get-WinEvent { param($FilterHashtable, $ErrorAction) return $script:events }
function New-TestEvent([string] $Threat, [string] $Resource, [datetime] $Time, [int] $Id = 1116) {
    $event = [pscustomobject]@{ Id = $Id; RecordId = 42; TimeCreated = $Time;
        Xml = "<Event><EventData><Data Name='Threat Name'>$Threat</Data><Data Name='Path'>$Resource</Data></EventData></Event>" }
    $event | Add-Member -MemberType ScriptMethod -Name ToXml -Value { return $this.Xml }
    return $event
}

$since = [datetime]'2026-10-24T12:00:00Z'
$archive = 'C:\Temp\micdrop-scan-control-unique\scanner-positive-control.zip'
$fresh = $since.AddSeconds(1)
$script:events = @(New-TestEvent 'Virus:DOS/EICAR_Test_File' "containerfile:_$archive; file:_$archive->scanner-positive-control.txt" $fresh)
if ($null -eq (Find-PositiveControlEvent $archive $since)) { throw 'Fresh archive detection was rejected.' }

foreach ($event in @(
    (New-TestEvent 'Virus:DOS/EICAR_Test_File' "file:_$archive" $since.AddSeconds(-1)),
    (New-TestEvent 'Virus:DOS/EICAR_Test_File' 'file:_C:\Temp\other\scanner-positive-control.zip' $fresh),
    (New-TestEvent 'Virus:DOS/EICAR_Test_File' "file:_$archive.other" $fresh),
    (New-TestEvent 'Virus:DOS/EICAR_Test_File' 'file:_C:\Temp\scanner-positive-control.txt' $fresh),
    (New-TestEvent 'OtherThreat' "file:_$archive" $fresh),
    (New-TestEvent 'Virus:DOS/EICAR_Test_File' "file:_$archive" $fresh 1117)
)) {
    $script:events = @($event)
    if ($null -ne (Find-PositiveControlEvent $archive $since)) {
        throw "Unrelated/stale evidence was accepted: $($event.Xml)"
    }
}
$script:events = @()
if ($null -ne (Find-PositiveControlEvent $archive $since)) { throw 'Missing evidence was accepted.' }
Write-Host 'All 8 Defender event-correlation cases passed.'

# Signature-update retry: load just that function and stand in for the scanner and the wait.
$updateFunction = $ast.Find({ param($node)
    $node -is [Management.Automation.Language.FunctionDefinitionAst] -and
    $node.Name -eq 'Update-DefenderSignatures'
}, $true)
if ($null -eq $updateFunction) { throw 'Signature-update retry was not found.' }
Invoke-Expression $updateFunction.Extent.Text

$script:exitCodes = @()
$script:labels = @()
$script:waits = @()
function Invoke-Defender([string] $Label, [string[]] $Arguments) {
    $script:labels += $Label
    $exitCode = $script:exitCodes[0]
    $script:exitCodes = @($script:exitCodes | Select-Object -Skip 1)
    return [pscustomobject]@{ ExitCode = $exitCode; Text = '' }
}
function Start-Sleep { param([int] $Seconds) $script:waits += $Seconds }
function Reset-UpdateCase([int[]] $ExitCodes) {
    $script:exitCodes = @($ExitCodes)
    $script:labels = @()
    $script:waits = @()
}

Reset-UpdateCase @(0)
Update-DefenderSignatures
if (($script:labels -join ',') -ne 'signature-update' -or $script:waits.Count -ne 0) {
    throw 'A signature update that succeeded at once was retried.'
}

Reset-UpdateCase @(2, 2, 0)
Update-DefenderSignatures
if (($script:labels -join ',') -ne 'signature-update,signature-update-2,signature-update-3') {
    throw "Unexpected signature-update attempts: $($script:labels -join ',')"
}
if (($script:waits -join ',') -ne '20,20') { throw "Unexpected signature-update waits: $($script:waits -join ',')" }

Reset-UpdateCase @(2, 2, 2)
$failure = $null
try { Update-DefenderSignatures } catch { $failure = $_.Exception.Message }
if ($failure -ne 'Defender signature update failed (exit 2).') {
    throw "Three failed signature updates did not stop the scan: $failure"
}
if ($script:labels.Count -ne 3 -or $script:waits.Count -ne 2) {
    throw 'The signature update was not attempted exactly three times.'
}
Write-Host 'All 3 Defender signature-update retry cases passed.'

# Preference-read retry: load just that function and stand in for Defender. The wait is the stand-in above.
$preferencesFunction = $ast.Find({ param($node)
    $node -is [Management.Automation.Language.FunctionDefinitionAst] -and
    $node.Name -eq 'Get-DefenderPreferences'
}, $true)
if ($null -eq $preferencesFunction) { throw 'Preference-read retry was not found.' }
Invoke-Expression $preferencesFunction.Extent.Text

$script:unanswered = 0
$script:reads = 0
function Get-MpPreference {
    $script:reads++
    if ($script:reads -le $script:unanswered) { throw 'Operation failed with the following error: 0x800106ba' }
    return [pscustomobject]@{ MAPSReporting = 0; ReadNumber = $script:reads }
}
function Reset-PreferenceCase([int] $Unanswered) {
    $script:unanswered = $Unanswered
    $script:reads = 0
    $script:waits = @()
}

Reset-PreferenceCase 0
if ((Get-DefenderPreferences).ReadNumber -ne 1 -or $script:waits.Count -ne 0) {
    throw 'Preferences that were read at once were read again.'
}

Reset-PreferenceCase 2
if ((Get-DefenderPreferences).ReadNumber -ne 3) { throw 'The preferences of the attempt that succeeded were not returned.' }
if (($script:waits -join ',') -ne '10,10') { throw "Unexpected preference-read waits: $($script:waits -join ',')" }

Reset-PreferenceCase 99
$failure = $null
try { $null = Get-DefenderPreferences } catch { $failure = $_.Exception.Message }
if ($failure -ne 'Operation failed with the following error: 0x800106ba') {
    throw "A Defender that never answered did not stop the scan with its own error: $failure"
}
if ($script:reads -ne 6 -or $script:waits.Count -ne 5) {
    throw 'The preferences were not read exactly six times.'
}
Write-Host 'All 3 Defender preference-read retry cases passed.'
