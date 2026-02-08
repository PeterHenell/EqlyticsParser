using Microsoft.Win32;
using System;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Windows;

namespace Frontend.Analytics
{
    /// <summary>
    /// Window for analyzing Parquet files using DuckDB queries.
    /// Supports multiple files open simultaneously.
    /// </summary>
    public partial class AnalyticsWindow : Window
    {
        private readonly List<AnalyticsQueryPanel> _panels = new();

        public AnalyticsWindow()
        {
            InitializeComponent();
            AppLogger.LogInfo("AnalyticsWindow created");
        }

        /// <summary>
        /// Creates a new AnalyticsWindow and loads the specified file.
        /// </summary>
        public AnalyticsWindow(string filePath) : this()
        {
            AppLogger.LogInfo($"AnalyticsWindow created with file: {filePath}");
            // Load the file after the window is shown
            Loaded += (s, e) => LoadFile(filePath);
        }

        private void OpenFileButton_Click(object sender, RoutedEventArgs e)
        {
            var openFileDialog = new OpenFileDialog
            {
                Title = "Select Parquet File",
                Filter = "Parquet Files (*.parquet)|*.parquet|All Files (*.*)|*.*",
                FilterIndex = 1
            };

            if (openFileDialog.ShowDialog() == true)
            {
                LoadFile(openFileDialog.FileName);
            }
        }

        /// <summary>
        /// Loads a Parquet file for analysis.
        /// </summary>
        public void LoadFile(string filePath)
        {
            AppLogger.LogInfo($"LoadFile called with: {filePath}");
            
            // Check if file exists
            if (!File.Exists(filePath))
            {
                var errorMsg = $"File not found: {filePath}";
                AppLogger.LogError(errorMsg);
                MessageBox.Show(
                    $"File not found:\n{filePath}",
                    "File Not Found",
                    MessageBoxButton.OK,
                    MessageBoxImage.Error);
                return;
            }

            // Check if file is already loaded
            if (_panels.Any(p => p.FilePath.Equals(filePath, StringComparison.OrdinalIgnoreCase)))
            {
                AppLogger.LogWarning($"File already loaded: {filePath}");
                MessageBox.Show(
                    "This file is already loaded.",
                    "File Already Open",
                    MessageBoxButton.OK,
                    MessageBoxImage.Information);
                return;
            }

            AppLogger.LogInfo("Validating schema...");
            
            // Validate the schema
            try
            {
                var (isValid, errorMessage, columns) = ParquetSchemaValidator.ValidateSchema(filePath);
                
                AppLogger.LogInfo($"Schema validation result: IsValid={isValid}, Error={errorMessage}");
                
                if (!isValid)
                {
                    var result = MessageBox.Show(
                        $"The file may not be a valid EQ Log Parquet file:\n\n{errorMessage}\n\nDo you want to open it anyway?",
                        "Schema Validation Warning",
                        MessageBoxButton.YesNo,
                        MessageBoxImage.Warning);

                    if (result != MessageBoxResult.Yes)
                    {
                        AppLogger.LogInfo("User declined to open file with invalid schema");
                        return;
                    }
                }
            }
            catch (Exception ex)
            {
                AppLogger.LogException(ex, "Schema validation");
                
                var result = MessageBox.Show(
                    $"Error validating file schema:\n\n{ex.Message}\n\nFull details logged to:\n{AppLogger.GetLogFilePath()}\n\nDo you want to try opening it anyway?",
                    "Validation Error",
                    MessageBoxButton.YesNo,
                    MessageBoxImage.Warning);

                if (result != MessageBoxResult.Yes)
                {
                    return;
                }
            }

            // Create and add the panel
            AppLogger.LogInfo("Creating AnalyticsQueryPanel...");
            
            try
            {
                var panel = new AnalyticsQueryPanel(filePath);
                panel.CloseRequested += Panel_CloseRequested;
                panel.SyncQueryRequested += Panel_SyncQueryRequested;
                
                _panels.Add(panel);
                PanelsContainer.Children.Add(panel);

                UpdateVisibility();
                AppLogger.LogInfo($"Successfully loaded file: {filePath}");
            }
            catch (Exception ex)
            {
                AppLogger.LogException(ex, "Creating AnalyticsQueryPanel");
                MessageBox.Show(
                    $"Error loading file:\n\n{ex.Message}\n\nFull details logged to:\n{AppLogger.GetLogFilePath()}",
                    "Load Error",
                    MessageBoxButton.OK,
                    MessageBoxImage.Error);
            }
        }

        private void Panel_CloseRequested(object? sender, EventArgs e)
        {
            if (sender is AnalyticsQueryPanel panel)
            {
                AppLogger.LogInfo($"Closing panel for: {panel.FilePath}");
                panel.SyncQueryRequested -= Panel_SyncQueryRequested;
                _panels.Remove(panel);
                PanelsContainer.Children.Remove(panel);
                UpdateVisibility();
            }
        }

        private void Panel_SyncQueryRequested(object? sender, string query)
        {
            if (sender is not AnalyticsQueryPanel sourcePanel)
                return;

            AppLogger.LogInfo($"Syncing query from {Path.GetFileName(sourcePanel.FilePath)} to {_panels.Count - 1} other panels");

            // Copy the query to all other panels
            foreach (var panel in _panels)
            {
                if (panel != sourcePanel)
                {
                    panel.QueryText = query;
                }
            }
        }

        private void UpdateVisibility()
        {
            var hasFiles = _panels.Count > 0;
            EmptyStatePanel.Visibility = hasFiles ? Visibility.Collapsed : Visibility.Visible;
            PanelsScrollViewer.Visibility = hasFiles ? Visibility.Visible : Visibility.Collapsed;
        }
    }
}
