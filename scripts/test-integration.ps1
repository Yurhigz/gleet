$ErrorActionPreference = "Stop"

$EsHost = if ($env:GLEET_TEST_HOST) { $env:GLEET_TEST_HOST } else { "http://localhost:9200" }
$EsUser = if ($env:GLEET_TEST_USER) { $env:GLEET_TEST_USER } else { "elastic" }
$EsPass = if ($env:ELASTIC_PASSWORD) { $env:ELASTIC_PASSWORD } else { "changeme" }
$ComposeFile = "deploy/docker/docker-compose.yml"

$Pair = "${EsUser}:${EsPass}"
$Encoded = [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes($Pair))
$Headers = @{ Authorization = "Basic $Encoded" }

Write-Host "[integration] Checking if Elasticsearch is already up at $EsHost..."
$ClusterUp = $false
try {
    $Resp = Invoke-RestMethod -Uri "$EsHost/_cluster/health" -Headers $Headers -TimeoutSec 3
    if ($Resp.status) {
        $ClusterUp = $true
    }
} catch {
    $ClusterUp = $false
}

if ($ClusterUp) {
    Write-Host "[integration] Cluster is already up. Skipping docker compose up."
} else {
    Write-Host "[integration] Cluster not reachable. Starting Docker stack..."
    docker compose -f $ComposeFile up -d --wait
    if ($LASTEXITCODE -ne 0) {
        throw "docker compose up failed with exit code $LASTEXITCODE"
    }
}

Write-Host "[integration] Waiting for Fleet agents to enroll in .fleet-agents..."
for ($i = 0; $i -lt 30; $i++) {
    try {
        $CountResp = Invoke-RestMethod -Uri "$EsHost/.fleet-agents/_count" -Headers $Headers -TimeoutSec 3
        if ($CountResp.count -ge 1) {
            Write-Host "[integration] Found $($CountResp.count) document(s) in .fleet-agents."
            break
        }
    } catch {
        # Index may not exist yet while Fleet Server is enrolling
    }
    Start-Sleep -Seconds 2
}

Write-Host "[integration] Running integration tests..."
$env:GLEET_TEST_HOST = $EsHost
$env:GLEET_TEST_USER = $EsUser
$env:GLEET_TEST_PASS = $EsPass
go test -tags=integration -race -v ./...
if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
}

Write-Host "[integration] Done. Docker containers are left running for manual inspection."
