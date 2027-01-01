# Benchmark Runner: Max vs Wazero vs Wasmer on QuickJS (qjs.wasm)
#
# Wasmer runs with both of its compilers: singlepass, the same class of fast compiler
# as Max, and Cranelift, its optimizing default. Wasmer caches compiled modules, so
# after the first run its times exclude compilation.
#
# Run it from the root of the repository: benchmark/bench-qjs.ps1
param (
    [string]$Mode = "all" # "cli", "go", or "all"
)

$ErrorActionPreference = "Stop"

$wasmPath = "examples/qjs.wasm"
if (-not (Test-Path $wasmPath)) {
    Write-Error "Could not find $wasmPath"
}

Write-Host "=========================================================="
Write-Host " QuickJS WebAssembly Benchmark (Max vs Wazero vs Wasmer)"
Write-Host "=========================================================="

# 1. Ensure max.exe is compiled
Write-Host "Building max.exe..."
go build -o max.exe ./cmd/max

$hasWazero = [bool](Get-Command wazero.exe -ErrorAction SilentlyContinue)
$hasWasmer = [bool](Get-Command wasmer.exe -ErrorAction SilentlyContinue)

if ($Mode -eq "cli" -or $Mode -eq "all") {
    Write-Host "`n>>> Running End-to-End CLI Benchmarks <<<"

    $workloads = @(
        @{ Name = "Fib(35) Recursion"; Script = "function fib(n){return n<2?n:fib(n-1)+fib(n-2)} console.log('fib(35)=', fib(35))" },
        @{ Name = "Sieve (2M primes)"; Script = "function sieve(n){let a=new Uint8Array(n);for(let i=2;i*i<n;i++)if(!a[i])for(let j=i*i;j<n;j+=i)a[j]=1;let c=0;for(let i=2;i<n;i++)if(!a[i])c++;return c} console.log('primes=', sieve(2000000))" },
        @{ Name = "Array Sort (50k)"; Script = "let a=[];for(let i=0;i<50000;i++)a.push(Math.sin(i));a.sort((x,y)=>x-y); console.log('len=', a.length)" },
        @{ Name = "Object Prop (50k)"; Script = "let o={};for(let i=0;i<50000;i++)o['k'+i]=i;let s=0;for(let i=0;i<50000;i++)s+=o['k'+i]; console.log('sum=', s)" },
        @{ Name = "String Regex (40k)"; Script = "let s='The quick brown fox jumps over the lazy dog. ';s=s.repeat(5000);let m=s.match(/(\w+)\s+/g); console.log('matches=', m.length)" }
    )

    $results = @()

    foreach ($w in $workloads) {
        Write-Host "`nBenchmarking $($w.Name)..."
        $row = [PSCustomObject]@{
            Workload = $w.Name
            MaxMs    = 0
            WazeroMs = 0
            WasmerSinglepassMs = 0
            WasmerCraneliftMs  = 0
        }

        # Max
        $tMax = (Measure-Command { .\max.exe run $wasmPath -- -e "$($w.Script)" }).TotalMilliseconds
        $row.MaxMs = [math]::Round($tMax, 1)
        Write-Host "  Max:    $($row.MaxMs) ms"

        # Wazero
        if ($hasWazero) {
            $tWazero = (Measure-Command { wazero.exe run $wasmPath -- -e "$($w.Script)" }).TotalMilliseconds
            $row.WazeroMs = [math]::Round($tWazero, 1)
            Write-Host "  Wazero: $($row.WazeroMs) ms"
        }

        # Wasmer
        if ($hasWasmer) {
            $tWasmer = (Measure-Command { wasmer.exe run --singlepass $wasmPath -- -e "$($w.Script)" }).TotalMilliseconds
            $row.WasmerSinglepassMs = [math]::Round($tWasmer, 1)
            Write-Host "  Wasmer (singlepass): $($row.WasmerSinglepassMs) ms"
            $tWasmer = (Measure-Command { wasmer.exe run --cranelift $wasmPath -- -e "$($w.Script)" }).TotalMilliseconds
            $row.WasmerCraneliftMs = [math]::Round($tWasmer, 1)
            Write-Host "  Wasmer (cranelift):  $($row.WasmerCraneliftMs) ms"
        }

        $results += $row
    }

    Write-Host "`n--- CLI Summary Table ---"
    $results | Format-Table -AutoSize
}

if ($Mode -eq "go" -or $Mode -eq "all") {
    Write-Host "`n>>> Running In-Process Go Benchmarks (Execution Loop) <<<"
    go test -v -bench="BenchmarkQJS" -run=^$ -benchtime=1s ./test/integration
}

