. "${PSScriptRoot}\utility.ps1"
. "${PSScriptRoot}\git-utility.ps1"

Set-Alias iu Invoke-Utility
Set-Alias sf Start-Fetch

Set-Variable -Name "FLAGS" -Value ""
if ($Env:PLUGIN_DEPTH) {
	Set-Variable -Name "FLAGS" -Value "--depth=$Env:PLUGIN_DEPTH"
}

if ($Env:PLUGIN_PR_CLONE_STRATEGY -eq "SourceBranch") {
	sf -flags ${FLAGS} -ref "${Env:DRONE_COMMIT_REF}"
	Write-Host "+ git checkout ${Env:DRONE_COMMIT_SHA} -B ${Env:DRONE_SOURCE_BRANCH}"
	iu git checkout ${Env:DRONE_COMMIT_SHA} -B ${Env:DRONE_SOURCE_BRANCH}
	exit 0
}

# fetch.uriProtocols lets a server that supports packfile URIs (e.g. GitStore
# snapshot packs) hand out a URL for a prebuilt pack that git downloads over
# https before the regular fetch negotiation. Servers that don't advertise
# the capability ignore it. The depth, if any, comes from PLUGIN_DEPTH.
#
# git fails the whole fetch if the pack can't be downloaded (e.g. the storage
# host is blocked by a firewall or proxy), so set HARNESS_GIT_DISABLE_PACKFILE_URIS=true
# to opt out.
Set-Variable -Name "URI_PROTOCOLS_CONFIG" -Value "fetch.uriProtocols=https"
if ($Env:HARNESS_GIT_DISABLE_PACKFILE_URIS -eq "true") {
	Set-Variable -Name "URI_PROTOCOLS_CONFIG" -Value $null
}

sf -flags ${FLAGS} -ref "+refs/heads/${Env:DRONE_COMMIT_BRANCH}" -config ${URI_PROTOCOLS_CONFIG}

if (Test-Path env:DRONE_COMMIT_BEFORE) {
	if ($env:DRONE_PR_MERGE_STRATEGY_BRANCH -eq "true") {
		Write-Host "+ git checkout $Env:DRONE_COMMIT_BRANCH"
		iu git checkout $Env:DRONE_COMMIT_BRANCH
	} else {
		# PR clone strategy is merge commit
		Write-Host "+ git checkout ${Env:DRONE_COMMIT_BEFORE} -B ${Env:DRONE_COMMIT_BRANCH}"
		iu git checkout ${Env:DRONE_COMMIT_BEFORE} -B ${Env:DRONE_COMMIT_BRANCH}
	}
} else {
	Write-Host "+ git checkout $Env:DRONE_COMMIT_BRANCH"
	iu git checkout $Env:DRONE_COMMIT_BRANCH
}

sf -flags $null -ref "${Env:DRONE_COMMIT_REF}"

Write-Host "+ git merge $Env:DRONE_COMMIT_SHA"
iu git merge $Env:DRONE_COMMIT_SHA