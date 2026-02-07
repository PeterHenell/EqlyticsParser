using System;
using System.IO;
using System.Threading;
using System.Threading.Tasks;
using System.Windows;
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
        private static readonly string SettingsFilePath = GetSettingsFilePath();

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
            }
            catch (Exception ex)
            {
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

            _cancellationTokenSource = new CancellationTokenSource();

            string modeDescription = mode == ParsingMode.ParseEntireFile 
                ? "Parsing entire file..." 
                : "Monitoring file...";
            
            LogStatus($"Starting: {modeDescription}");
            UpdateParsingStatus(true, mode);

            try
            {
                _parsingTask = Task.Run(() => RunParser(mode, _cancellationTokenSource.Token), _cancellationTokenSource.Token);
                await _parsingTask;
                
                if (mode == ParsingMode.ParseEntireFile)
                {
                    LogStatus($"Parsing completed. Total actions processed: {_totalActionsProcessed}");
                }
                else
                {
                    LogStatus("Monitoring stopped.");
                }
            }
            catch (OperationCanceledException)
            {
                LogStatus("Parsing stopped by user.");
            }
            catch (Exception ex)
            {
                LogStatus($"Error during parsing: {ex.Message}");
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
                });
            }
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
            }
            else
            {
                Title = "EQ Log Parser";
                ParseFileButton.Content = "Parse Entire File";
                MonitorFileButton.Content = "Monitor File";
            }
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
            int batchSize = 1000;
            string playerName = string.Empty;

            Dispatcher.Invoke(() =>
            {
                logFilePath = LogFilePathTextBox.Text;
                outputFolder = OutputFolderTextBox.Text;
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
            if (mode == ParsingMode.ParseEntireFile)
            {
                source = new EqLogSource(logFilePath);
                LogStatus("Reading entire log file...");
            }
            else
            {
                source = new EqLogStreamSource(logFolder, logFileName);
                LogStatus("Monitoring for new log entries...");
                LogStatus("(Note: Only new entries will be processed. Batches flush every 5 seconds or when full.)");
            }

            var consumer = new SingleFilePerBatchConsumer(outputFolder);
            var roosterService = RoosterService.CreateEmpty();

            // Subscribe to batch consumed events for status updates
            consumer.OnBatchConsumed += (count) =>
            {
                _totalActionsProcessed += count;
                LogStatus($"Batch written: {count} actions (Total: {_totalActionsProcessed})");
            };

            LogStatus("Parser started.");

            PlayerActionPipeline.RunAsPlayerConsumer(playerName, source, consumer, batchSize, roosterService, cancellationToken);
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
            SaveConfiguration();
            _cancellationTokenSource?.Cancel();
            base.OnClosing(e);
        }
    }
}
