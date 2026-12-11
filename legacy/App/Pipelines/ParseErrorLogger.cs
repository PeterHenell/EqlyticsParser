using System;
using System.IO;
using System.Threading;

namespace App.Pipelines
{
    /// <summary>
    /// Thread-safe logger for recording lines that failed to parse.
    /// Logs are written to a file in the application's working directory.
    /// </summary>
    public class ParseErrorLogger : IDisposable
    {
        private readonly StreamWriter _writer;
        private readonly object _lock = new();
        private bool _disposed;
        private int _errorCount;

        public int ErrorCount => _errorCount;
        public string LogFilePath { get; }

        public ParseErrorLogger(string? logFileName = null)
        {
            logFileName ??= $"parse_errors_{DateTime.Now:yyyy-MM-dd_HH-mm-ss}.log";
            LogFilePath = Path.Combine(AppContext.BaseDirectory, logFileName);
            
            _writer = new StreamWriter(LogFilePath, append: true)
            {
                AutoFlush = true
            };
            
            _writer.WriteLine($"=== Parse Error Log Started: {DateTime.Now:yyyy-MM-dd HH:mm:ss} ===");
            _writer.WriteLine();
        }

        public void LogError(string line, Exception? exception = null, string? context = null)
        {
            if (_disposed) return;

            lock (_lock)
            {
                Interlocked.Increment(ref _errorCount);
                
                _writer.WriteLine($"[{DateTime.Now:yyyy-MM-dd HH:mm:ss.fff}] Parse Error #{_errorCount}");
                
                if (!string.IsNullOrEmpty(context))
                {
                    _writer.WriteLine($"  Context: {context}");
                }
                
                _writer.WriteLine($"  Line: {line}");
                
                if (exception != null)
                {
                    _writer.WriteLine($"  Exception: {exception.GetType().Name}: {exception.Message}");
                    if (exception.InnerException != null)
                    {
                        _writer.WriteLine($"  Inner: {exception.InnerException.Message}");
                    }
                }
                
                _writer.WriteLine();
            }
        }

        public void LogSummary()
        {
            if (_disposed) return;

            lock (_lock)
            {
                _writer.WriteLine();
                _writer.WriteLine($"=== Parse Error Log Ended: {DateTime.Now:yyyy-MM-dd HH:mm:ss} ===");
                _writer.WriteLine($"Total errors logged: {_errorCount}");
            }
        }

        public void Dispose()
        {
            if (_disposed) return;
            _disposed = true;

            lock (_lock)
            {
                LogSummary();
                _writer.Dispose();
            }
        }
    }
}
