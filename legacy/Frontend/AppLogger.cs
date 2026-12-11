using System;
using System.IO;
using System.Runtime.CompilerServices;

namespace Frontend
{
    /// <summary>
    /// Simple application logger that writes to a log file in the app directory.
    /// </summary>
    public static class AppLogger
    {
        private static readonly object _lock = new();
        private static readonly string LogFilePath;
        private static bool _initialized;

        static AppLogger()
        {
            var logFolder = Path.Combine(
                Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
                "EQLogParser",
                "Logs");
            
            Directory.CreateDirectory(logFolder);
            LogFilePath = Path.Combine(logFolder, $"app_{DateTime.Now:yyyy-MM-dd}.log");
        }

        public static string GetLogFilePath() => LogFilePath;

        public static void Log(
            string message, 
            LogLevel level = LogLevel.Info,
            [CallerMemberName] string memberName = "",
            [CallerFilePath] string filePath = "",
            [CallerLineNumber] int lineNumber = 0)
        {
            try
            {
                lock (_lock)
                {
                    var fileName = Path.GetFileName(filePath);
                    var timestamp = DateTime.Now.ToString("yyyy-MM-dd HH:mm:ss.fff");
                    var logEntry = $"[{timestamp}] [{level}] [{fileName}:{memberName}:{lineNumber}] {message}";

                    File.AppendAllText(LogFilePath, logEntry + Environment.NewLine);

                    if (!_initialized)
                    {
                        _initialized = true;
                        Log($"=== Application Log Started ===", LogLevel.Info);
                        Log($"Log file: {LogFilePath}", LogLevel.Info);
                    }
                }
            }
            catch
            {
                // Silently fail if logging fails
            }
        }

        public static void LogException(
            Exception ex, 
            string context = "",
            [CallerMemberName] string memberName = "",
            [CallerFilePath] string filePath = "",
            [CallerLineNumber] int lineNumber = 0)
        {
            var message = string.IsNullOrEmpty(context) 
                ? $"Exception: {ex.GetType().Name}" 
                : $"Exception in {context}: {ex.GetType().Name}";

            Log(message, LogLevel.Error, memberName, filePath, lineNumber);
            Log($"  Message: {ex.Message}", LogLevel.Error, memberName, filePath, lineNumber);
            
            if (ex.InnerException != null)
            {
                Log($"  Inner Exception: {ex.InnerException.GetType().Name}: {ex.InnerException.Message}", LogLevel.Error, memberName, filePath, lineNumber);
            }

            Log($"  Stack Trace: {ex.StackTrace}", LogLevel.Error, memberName, filePath, lineNumber);
        }

        public static void LogDebug(string message,
            [CallerMemberName] string memberName = "",
            [CallerFilePath] string filePath = "",
            [CallerLineNumber] int lineNumber = 0)
            => Log(message, LogLevel.Debug, memberName, filePath, lineNumber);

        public static void LogInfo(string message,
            [CallerMemberName] string memberName = "",
            [CallerFilePath] string filePath = "",
            [CallerLineNumber] int lineNumber = 0)
            => Log(message, LogLevel.Info, memberName, filePath, lineNumber);

        public static void LogWarning(string message,
            [CallerMemberName] string memberName = "",
            [CallerFilePath] string filePath = "",
            [CallerLineNumber] int lineNumber = 0)
            => Log(message, LogLevel.Warning, memberName, filePath, lineNumber);

        public static void LogError(string message,
            [CallerMemberName] string memberName = "",
            [CallerFilePath] string filePath = "",
            [CallerLineNumber] int lineNumber = 0)
            => Log(message, LogLevel.Error, memberName, filePath, lineNumber);
    }

    public enum LogLevel
    {
        Debug,
        Info,
        Warning,
        Error
    }
}
