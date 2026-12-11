function Start-Fetch {
    param (
        $flags,
        $ref,
        # Optional "key=value" passed to git as `-c key=value` (before the fetch subcommand).
        $config
    )

    $gitConfig = @()
    $gitConfigText = ""
    if (-not [string]::IsNullOrEmpty($config)) {
        $gitConfig = @("-c", $config)
        $gitConfigText = "-c ${config} "
    }

    if ([string]::IsNullOrEmpty($ref)) {
        Write-Host "+ git ${gitConfigText}fetch origin"
        iu git @gitConfig fetch origin
    } elseif([string]::IsNullOrEmpty($flags)) {
        Write-Host "+ git ${gitConfigText}fetch origin ${ref}:"
        iu git @gitConfig fetch origin "${ref}:"
    } else {
        Write-Host "+ git ${gitConfigText}fetch ${flags} origin ${ref}:"
        iu git @gitConfig fetch ${flags} origin "${ref}:"
    }
}