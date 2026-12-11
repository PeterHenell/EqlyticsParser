using System;
using System.Diagnostics;
using System.IO;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Threading;
using App.Configuration;
using App.Pipelines;
using App.Pipelines.Consumers;
using App.Pipelines.Producers;
using Microsoft.Win32;
using ParseService.Services.RaidServices;

namespace Frontend
{
    public partial class MainWindow : Window
    {
        private ConfigurationManager? _configManager;
        private CancellationTokenSource? _cancellationTokenSource;
        private Task? _parsingTask;
        private string _playerName = string.Empty;
        private string _server = string.Empty;
        private int _totalActionsProcessed = 0;
        private int _totalParseErrors = 0;
        private string? _parseErrorLogPath;
        private string? _outputFilePath;
        private static readonly string SettingsFilePath = GetSettingsFilePath();

        // Timer for elapsed time display
        private DispatcherTimer? _elapsedTimer;
        private DateTime _parsingStartTime;

        private enum ParsingMode
        {
            ParseEntireFile,
            MonitorFile
        }

        private static string GetSettingsFilePath()
        {
            var appDataFolder = Path.Combine(
                Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
                "EQLogParser");
            Directory.CreateDirectory(appDataFolder);
            return Path.Combine(appDataFolder, "settings.json");
        }

        public MainWindow()
        {
            InitializeComponent();
            AppLogger.LogInfo("MainWindow initialized");
            LoadConfiguration();
        }

        private void LoadConfiguration()
        {
            try
            {
                _configManager = ConfigurationManager.FromFilePath(SettingsFilePath);
                
                LogFilePathTextBox.Text = _configManager.Config.logfile_path;
                OutputFolderTextBox.Text = _configManager.Config.output_folder;
                BatchSizeTextBox.Text = _configManager.Config.batch_size.ToString();

                if (!string.IsNullOrEmpty(_configManager.Config.logfile_path))
                {
                    ParseLogFileName(_configManager.Config.logfile_path);
                }

                LogStatus("Configuration loaded successfully.");
                LogStatus($"Settings stored at: {SettingsFilePath}");
                LogStatus($"Application log: {AppLogger.GetLogFilePath()}");
                LogStatus("Output format: Parquet (query with DuckDB: SELECT * FROM 'file.parquet')");
            }
            catch (Exception ex)
            {
                AppLogger.LogException(ex, "LoadConfiguration");
                LogStatus($"Error loading configuration: {ex.Message}");
                _configManager = ConfigurationManager.FromFilePath(SettingsFilePath);
            }

            ValidateInputs();
        }

        private void BrowseLogFileButton_Click(object sender, RoutedEventArgs e)
        {
            var openFileDialog = new OpenFileDialog
            {
                Title = "Select EQ Log File",
                Filter = "Log Files (*.txt)|*.txt|All Files (*.*)|*.*",
                FilterIndex = 1
            };

            if (!string.IsNullOrEmpty(LogFilePathTextBox.Text))
            {
                var directory = Path.GetDirectoryName(LogFilePathTextBox.Text);
                if (Directory.Exists(directory))
                {
                    openFileDialog.InitialDirectory = directory;
                }
            }

            if (openFileDialog.ShowDialog() == true)
            {
                LogFilePathTextBox.Text = openFileDialog.FileName;
                ParseLogFileName(openFileDialog.FileName);
                SaveConfiguration();
                ValidateInputs();
            }
        }

        private void BrowseOutputFolderButton_Click(object sender, RoutedEventArgs e)
        {
            var folderDialog = new OpenFolderDialog
            {
                Title = "Select Output Folder"
            };

            if (!string.IsNullOrEmpty(OutputFolderTextBox.Text) && Directory.Exists(OutputFolderTextBox.Text))
            {
                folderDialog.InitialDirectory = OutputFolderTextBox.Text;
            }

            if (folderDialog.ShowDialog() == true)
            {
                OutputFolderTextBox.Text = folderDialog.FolderName;
                SaveConfiguration();
                ValidateInputs();
            }
        }

        private void ParseLogFileName(string logFilePath)
        {
            try
            {
                var logFileName = Path.GetFileName(logFilePath);
                string[] components = logFileName.Replace(".txt", "").Split("_");

                if (components.Length == 3 && components[0].Equals("eqlog", StringComparison.OrdinalIgnoreCase))
                {
                    _playerName = components[1];
                    _server = components[2];
                    
                    PlayerNameTextBlock.Text = _playerName;
                    ServerTextBlock.Text = _server;
                    
                    LogStatus($"Detected player: {_playerName} on server: {_server}");
                }
                else
                {
                    _playerName = string.Empty;
                    _server = string.Empty;
                    PlayerNameTextBlock.Text = "(invalid format)";
                    ServerTextBlock.Text = "(invalid format)";
                    LogStatus("Warning: Log file name must follow pattern: eqlog_CharacterName_server.txt");
                }
            }
            catch (Exception ex)
            {
                AppLogger.LogException(ex, "ParseLogFileName");
                LogStatus($"Error parsing log file name: {ex.Message}");
            }
        }

        private void ValidateInputs()
        {
            bool isValid = !string.IsNullOrWhiteSpace(LogFilePathTextBox.Text) &&
                           File.Exists(LogFilePathTextBox.Text) &&
                           !string.IsNullOrWhiteSpace(OutputFolderTextBox.Text) &&
                           int.TryParse(BatchSizeTextBox.Text, out int batchSize) &&
                           batchSize > 0 &&
                           !string.IsNullOrWhiteSpace(_playerName);

            bool canStart = isValid && _parsingTask == null;
            ParseFileButton.IsEnabled = canStart;
            MonitorFileButton.IsEnabled = canStart;
        }

        private async void ParseFileButton_Click(object sender, RoutedEventArgs e)
        {
            await StartParsing(ParsingMode.ParseEntireFile);
        }

        private async void MonitorFileButton_Click(object sender, RoutedEventArgs e)
        {
            await StartParsing(ParsingMode.MonitorFile);
        }

        private void OpenDbFolderButton_Click(object sender, RoutedEventArgs e)
        {
            var folder = OutputFolderTextBox.Text;
            
            if (string.IsNullOrWhiteSpace(folder))
            {
                MessageBox.Show("Please set an output folder first.", "No Folder Set", MessageBoxButton.OK, MessageBoxImage.Information);
                return;
            }

            if (!Directory.Exists(folder))
            {
                var result = MessageBox.Show(
                    $"The folder does not exist:\n{folder}\n\nWould you like to create it?",
                    "Folder Not Found",
                    MessageBoxButton.YesNo,
                    MessageBoxImage.Question);

                if (result == MessageBoxResult.Yes)
                {
                    try
                    {
                        Directory.CreateDirectory(folder);
                    }
                    catch (Exception ex)
                    {
                        MessageBox.Show($"Failed to create folder:\n{ex.Message}", "Error", MessageBoxButton.OK, MessageBoxImage.Error);
                        return;
                    }
                }
                else
                {
                    return;
                }
            }

            try
            {
                Process.Start(new ProcessStartInfo
                {
                    FileName = folder,
                    UseShellExecute = true
                });
            }
            catch (Exception ex)
            {
                AppLogger.LogException(ex, "OpenDbFolderButton_Click");
                MessageBox.Show($"Failed to open folder:\n{ex.Message}", "Error", MessageBoxButton.OK, MessageBoxImage.Error);
            }
        }

        private async Task StartParsing(ParsingMode mode)
        {
            if (!ValidateBeforeStart())
            {
                return;
            }

            SaveConfiguration();

            ParseFileButton.IsEnabled = false;
            MonitorFileButton.IsEnabled = false;
            StopButton.IsEnabled = true;
            _totalActionsProcessed = 0;
            _totalParseErrors = 0;
            _parseErrorLogPath = null;
            _outputFilePath = null;

            _cancellationTokenSource = new CancellationTokenSource();

            string modeDescription = mode == ParsingMode.ParseEntireFile 
                ? "Parsing entire file..." 
                : "Monitoring file...";
            
            LogStatus($"Starting: {modeDescription}");
            UpdateParsingStatus(true, mode);

            bool hasError = false;
            string? errorMessage = null;

            try
            {
                _parsingTask = Task.Run(() => RunParser(mode, _cancellationTokenSource.Token), _cancellationTokenSource.Token);
                await _parsingTask;
                
                if (mode == ParsingMode.ParseEntireFile)
                {
                    LogStatus($"Parsing completed successfully. Total actions processed: {_totalActionsProcessed}");
                }
                else
                {
                    LogStatus("Monitoring stopped.");
                }
                
                // Report output file location
                if (!string.IsNullOrEmpty(_outputFilePath))
                {
                    LogStatus($"Output written to: {_outputFilePath}");
                    LogStatus($"Query with: duckdb -readonly \"{_outputFilePath}\"");
                }
                
                // Report parse errors summary
                if (_totalParseErrors > 0)
                {
                    LogStatus($"WARNING: {_totalParseErrors} line(s) could not be parsed and were skipped.");
                    if (!string.IsNullOrEmpty(_parseErrorLogPath))
                    {
                        LogStatus($"Parse errors logged to: {_parseErrorLogPath}");
                    }
                }
            }
            catch (OperationCanceledException)
            {
                LogStatus("Parsing stopped by user.");
                
                // Still report output file if any data was written
                if (!string.IsNullOrEmpty(_outputFilePath))
                {
                    LogStatus($"Partial output written to: {_outputFilePath}");
                    LogStatus($"Query with: duckdb -readonly \"{_outputFilePath}\"");
                }
                
                if (_totalParseErrors > 0)
                {
                    LogStatus($"Note: {_totalParseErrors} line(s) could not be parsed before stopping.");
                    if (!string.IsNullOrEmpty(_parseErrorLogPath))
                    {
                        LogStatus($"Parse errors logged to: {_parseErrorLogPath}");
                    }
                }
            }
            catch (Exception ex)
            {
                hasError = true;
                errorMessage = GetFullExceptionMessage(ex);
                AppLogger.LogException(ex, "StartParsing");
                LogStatus($"ERROR: Parsing failed!");
                LogStatus($"Error details: {errorMessage}");
            }
            finally
            {
                _parsingTask = null;
                _cancellationTokenSource?.Dispose();
                _cancellationTokenSource = null;
                
                Dispatcher.Invoke(() =>
                {
                    ParseFileButton.IsEnabled = true;
                    MonitorFileButton.IsEnabled = true;
                    StopButton.IsEnabled = false;
                    UpdateParsingStatus(false, mode);
                    ValidateInputs();

                    // Show error message box if there was an error
                    if (hasError)
                    {
                        Title = "EQ Log Parser - ERROR";
                        MessageBox.Show(
                            $"Parsing failed with an error:\n\n{errorMessage}\n\nFull details logged to:\n{AppLogger.GetLogFilePath()}",
                            "Parsing Error",
                            MessageBoxButton.OK,
                            MessageBoxImage.Error);
                        Title = "EQ Log Parser";
                    }
                });
            }
        }

        private static string GetFullExceptionMessage(Exception ex)
        {
            var message = ex.Message;
            var inner = ex.InnerException;
            while (inner != null)
            {
                message += $"\n  -> {inner.Message}";
                inner = inner.InnerException;
            }
            return message;
        }

        private void UpdateParsingStatus(bool isParsing, ParsingMode mode)
        {
            if (isParsing)
            {
                string statusText = mode == ParsingMode.ParseEntireFile 
                    ? "PARSING FILE..." 
                    : "MONITORING...";
                Title = $"EQ Log Parser - {statusText}";
                
                if (mode == ParsingMode.ParseEntireFile)
                {
                    ParseFileButton.Content = "Parsing...";
                }
                else
                {
                    MonitorFileButton.Content = "Monitoring...";
                }

                // Start the elapsed time timer
                StartElapsedTimer();
            }
            else
            {
                Title = "EQ Log Parser";
                ParseFileButton.Content = "Parse Entire File";
                MonitorFileButton.Content = "Monitor File";

                // Stop and dispose the elapsed time timer
                StopElapsedTimer();
            }
        }

        private void StartElapsedTimer()
        {
            _parsingStartTime = DateTime.Now;
            _elapsedTimer = new DispatcherTimer
            {
                Interval = TimeSpan.FromSeconds(1)
            };
            _elapsedTimer.Tick += ElapsedTimer_Tick;
            _elapsedTimer.Start();
            
            // Set initial text
            StopButton.Content = "Stop (0s)";
        }

        private void StopElapsedTimer()
        {
            _elapsedTimer?.Stop();
            _elapsedTimer = null;
            StopButton.Content = "Stop";
        }

        private void ElapsedTimer_Tick(object? sender, EventArgs e)
        {
            var elapsed = DateTime.Now - _parsingStartTime;
            StopButton.Content = $"Stop ({(int)elapsed.TotalSeconds}s)";
        }

        private bool ValidateBeforeStart()
        {
            if (!File.Exists(LogFilePathTextBox.Text))
            {
                MessageBox.Show("Log file does not exist.", "Validation Error", MessageBoxButton.OK, MessageBoxImage.Error);
                return false;
            }

            if (!int.TryParse(BatchSizeTextBox.Text, out int batchSize) || batchSize <= 0)
            {
                MessageBox.Show("Batch size must be a positive integer.", "Validation Error", MessageBoxButton.OK, MessageBoxImage.Error);
                return false;
            }

            if (string.IsNullOrWhiteSpace(_playerName))
            {
                MessageBox.Show("Could not determine player name from log file. Please select a valid EQ log file.", "Validation Error", MessageBoxButton.OK, MessageBoxImage.Error);
                return false;
            }

            return true;
        }

        private void SaveConfiguration()
        {
            if (_configManager != null)
            {
                _configManager.Config.logfile_path = LogFilePathTextBox.Text;
                _configManager.Config.output_folder = OutputFolderTextBox.Text;
                
                if (int.TryParse(BatchSizeTextBox.Text, out int batchSize))
                {
                    _configManager.Config.batch_size = batchSize;
                }

                _configManager.SaveState();
                LogStatus("Configuration saved.");
            }
        }

        private void RunParser(ParsingMode mode, CancellationToken cancellationToken)
        {
            string logFilePath = string.Empty;
            string outputFolder = string.Empty;
            string? outputFileName = null;
            int batchSize = 1000;
            string playerName = string.Empty;

            Dispatcher.Invoke(() =>
            {
                logFilePath = LogFilePathTextBox.Text;
                outputFolder = OutputFolderTextBox.Text;
                outputFileName = string.IsNullOrWhiteSpace(OutputFileNameTextBox.Text) 
                    ? null 
                    : OutputFileNameTextBox.Text.Trim();
                int.TryParse(BatchSizeTextBox.Text, out batchSize);
                playerName = _playerName;
            });

            var logFolder = Path.GetDirectoryName(logFilePath)!;
            var logFileName = Path.GetFileName(logFilePath);

            LogStatus($"Log file: {logFilePath}");
            LogStatus($"Output folder: {outputFolder}");
            LogStatus($"Batch size: {batchSize}");
            LogStatus($"Player name: {playerName}");

            // Create the appropriate source based on the mode
            ILogSource source;
            IPlayerActionConsumer consumer;
            
            if (mode == ParsingMode.ParseEntireFile)
            {
                source = new EqLogSource(logFilePath);
                LogStatus("Reading entire log file...");
                
                // Use single-file ParquetFileConsumer for batch parsing
                var parquetConsumer = new ParquetFileConsumer(outputFolder, outputFileName);
                consumer = parquetConsumer;
                _outputFilePath = parquetConsumer.OutputFilePath;
                
                LogStatus($"Output file: {parquetConsumer.OutputFilePath}");
                LogStatus("Query with DuckDB:");
                LogStatus($"  SELECT * FROM '{parquetConsumer.OutputFilePath}'");
            }
            else
            {
                source = new EqLogStreamSource(logFolder, logFileName);
                LogStatus("Monitoring for new log entries...");
                
                // Use StreamingParquetConsumer for live monitoring - allows concurrent DuckDB queries
                var streamingConsumer = new StreamingParquetConsumer(outputFolder, outputFileName);
                consumer = streamingConsumer;
                _outputFilePath = streamingConsumer.GlobPattern;
                
                LogStatus($"Output folder: {outputFolder}");
                LogStatus("Each batch writes to a separate file for live querying.");
                LogStatus("Query with DuckDB while monitoring:");
                LogStatus($"  SELECT * FROM '{streamingConsumer.GlobPattern}'");
            }
            
            var roosterService = RoosterService.CreateEmpty();

            // Subscribe to batch consumed events for status updates
            consumer.OnBatchConsumed += (count) =>
            {
                _totalActionsProcessed += count;
                LogStatus($"Batch processed: {count} actions (Total: {_totalActionsProcessed})");
            };

            // Subscribe to parse error events
            Action<int, string> parseErrorHandler = (errorCount, line) =>
            {
                _totalParseErrors = errorCount;
                
                // Capture the log path on first error
                if (errorCount == 1)
                {
                    _parseErrorLogPath = Path.Combine(AppContext.BaseDirectory, $"parse_errors_{DateTime.Now:yyyy-MM-dd_HH-mm-ss}.log");
                }
                
                // Only log every 10th error to avoid flooding the status log
                if (errorCount == 1 || errorCount % 10 == 0)
                {
                    LogStatus($"Parse error #{errorCount}: Line skipped (see error log for details)");
                }
            };

            try
            {
                PlayerActionPipeline.OnParseError += parseErrorHandler;
                
                LogStatus("Parser started. Output will be written to Parquet format.");
                LogStatus("Lines that cannot be parsed will be skipped and logged.");

                PlayerActionPipeline.RunAsPlayerConsumer(playerName, source, consumer, batchSize, roosterService, cancellationToken);
            }
            finally
            {
                PlayerActionPipeline.OnParseError -= parseErrorHandler;
                
                // Dispose the consumer if it implements IDisposable
                if (consumer is IDisposable disposable)
                {
                    disposable.Dispose();
                }
                
                if (mode == ParsingMode.ParseEntireFile)
                {
                    LogStatus("Writing Parquet file...");
                }
                else
                {
                    LogStatus("Monitoring stopped. All batch files written.");
                }
            }
        }

        private void StopButton_Click(object sender, RoutedEventArgs e)
        {
            LogStatus("Stop requested. Stopping parser...");
            StopButton.IsEnabled = false;
            _cancellationTokenSource?.Cancel();
        }

        private void LogStatus(string message)
        {
            var timestamp = DateTime.Now.ToString("HH:mm:ss");
            var logMessage = $"[{timestamp}] {message}{Environment.NewLine}";

            if (Dispatcher.CheckAccess())
            {
                StatusTextBox.Text += logMessage;
                StatusTextBox.ScrollToEnd();
            }
            else
            {
                Dispatcher.Invoke(() =>
                {
                    StatusTextBox.Text += logMessage;
                    StatusTextBox.ScrollToEnd();
                });
            }
        }

        protected override void OnClosing(System.ComponentModel.CancelEventArgs e)
        {
            AppLogger.LogInfo("Application closing");
            StopElapsedTimer();
            SaveConfiguration();
            _cancellationTokenSource?.Cancel();
            base.OnClosing(e);
        }
    }
}
