// Copyright 2026 The GameSeal Authors
// SPDX-License-Identifier: Apache-2.0

#if UNITY_EDITOR
using System;
using System.Diagnostics;
using System.IO;
using UnityEditor;
using UnityEditor.Build;
using UnityEditor.Build.Reporting;
using UnityEngine;

namespace GameSeal.Unity
{
    /// <summary>
    /// Ultra-thin Unity build hook (单核三壳). Contains zero watermarking or
    /// cryptography logic; delegates exclusively to the local `gameseal` CLI.
    /// </summary>
    public sealed class GameSealBuildHook : IPreprocessBuildWithReport, IPostprocessBuildWithReport
    {
        public int callbackOrder => -100;

        static GameSealBuildHook()
        {
            // Crash-safety net: restore staging if Unity reloads domain unexpectedly.
            AppDomain.CurrentDomain.DomainUnload += (_, __) => TryRestoreSilent();
        }

        public void OnPreprocessBuild(BuildReport report)
        {
            string projectRoot = Path.GetFullPath(Path.Combine(Application.dataPath, ".."));
            if (!File.Exists(Path.Combine(projectRoot, "gameseal.yaml")))
            {
                return;
            }

            int code = RunGameSeal(projectRoot, "stage apply --json");
            if (code != 0)
            {
                TryRestoreSilent();
                throw new BuildFailedException($"GameSeal stage apply failed (exit code {code}).");
            }
            AssetDatabase.Refresh(ImportAssetOptions.ForceSynchronousImport);
        }

        public void OnPostprocessBuild(BuildReport report)
        {
            string projectRoot = Path.GetFullPath(Path.Combine(Application.dataPath, ".."));
            if (!File.Exists(Path.Combine(projectRoot, "gameseal.yaml")))
            {
                return;
            }
            try
            {
                RunGameSeal(projectRoot, "stage restore --json");
            }
            finally
            {
                AssetDatabase.Refresh(ImportAssetOptions.ForceSynchronousImport);
            }
        }

        private static void TryRestoreSilent()
        {
            try
            {
                string projectRoot = Path.GetFullPath(Path.Combine(Application.dataPath, ".."));
                if (Directory.Exists(Path.Combine(projectRoot, ".gameseal-staging")))
                {
                    RunGameSeal(projectRoot, "stage restore --json");
                }
            }
            catch
            {
                // Best-effort cleanup on domain unload.
            }
        }

        private static int RunGameSeal(string workingDir, string args)
        {
            string bin = Environment.GetEnvironmentVariable("GAMESEAL_BIN") ?? "gameseal";
            var psi = new ProcessStartInfo
            {
                FileName = bin,
                Arguments = args,
                WorkingDirectory = workingDir,
                UseShellExecute = false,
                RedirectStandardOutput = true,
                RedirectStandardError = true,
                CreateNoWindow = true,
            };
            using var proc = Process.Start(psi);
            if (proc == null) return 1;
            string stdout = proc.StandardOutput.ReadToEnd();
            string stderr = proc.StandardError.ReadToEnd();
            proc.WaitForExit();
            if (proc.ExitCode != 0)
            {
                UnityEngine.Debug.LogError($"[GameSeal] exit={proc.ExitCode}\n{stdout}\n{stderr}");
            }
            return proc.ExitCode;
        }
    }
}
#endif
