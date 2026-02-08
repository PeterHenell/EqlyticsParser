using DuckDB.NET.Data;
using System;
using System.Data;
using System.IO;
using System.Threading.Tasks;
using System.Windows;
using System.Windows.Controls;
using System.Windows.Input;

namespace Frontend.Analytics
{
    /// <summary>
    /// A panel for querying a single Parquet file using DuckDB.
    /// </summary>
    public partial class AnalyticsQueryPanel : UserControl
    {
        private readonly string _filePath;
        private readonly string _tableAlias;

        /// <summary>
        /// Event raised when the user requests to close this panel.
        /// </summary>
        public event EventHandler? CloseRequested;

        /// <summary>
        /// Event raised when the user wants to sync the query to all other panels.
        /// The string parameter contains the query text to sync.
        /// </summary>
        public event EventHandler<string>? SyncQueryRequested;

        /// <summary>
        /// Gets the file path associated with this panel.
        /// </summary>
        public string FilePath => _filePath;

        /// <summary>
        /// Gets or sets the query text.
        /// </summary>
        public string QueryText
        {
            get => QueryTextBox.Text;
            set => QueryTextBox.Text = value;
        }

        public AnalyticsQueryPanel(string filePath)
        {
            InitializeComponent();

            _filePath = filePath;
            _tableAlias = "data";

            AppLogger.LogInfo($"Creating AnalyticsQueryPanel for: {filePath}");

            // Set up the UI
            FileNameTextBlock.Text = Path.GetFileName(filePath);
            FileNameTextBlock.ToolTip = filePath;

            // Load file info
            LoadFileInfo();

            // Set default query
            QueryTextBox.Text = $@"SELECT 
    ActingActor,
    Action,
    COUNT(*) as Count,
    SUM(Amount) as TotalAmount
FROM {_tableAlias}
WHERE Amount IS NOT NULL
GROUP BY ActingActor, Action
ORDER BY TotalAmount DESC
LIMIT 100";

            // Add keyboard shortcut for Ctrl+Enter
            QueryTextBox.PreviewKeyDown += QueryTextBox_PreviewKeyDown;
        }

        private void QueryTextBox_PreviewKeyDown(object sender, KeyEventArgs e)
        {
            if (e.Key == Key.Enter && Keyboard.Modifiers == ModifierKeys.Control)
            {
                e.Handled = true;
                _ = ExecuteQueryAsync();
            }
        }

        private void LoadFileInfo()
        {
            AppLogger.LogDebug($"Loading file info for: {_filePath}");
            
            var (rowCount, error) = ParquetSchemaValidator.GetRowCount(_filePath);
            
            if (error != null)
            {
                AppLogger.LogError($"Error loading file info: {error}");
                FileInfoTextBlock.Text = $"Error: {error}";
            }
            else
            {
                FileInfoTextBlock.Text = $"{rowCount:N0} rows";
            }
        }

        private void CloseButton_Click(object sender, RoutedEventArgs e)
        {
            CloseRequested?.Invoke(this, EventArgs.Empty);
        }

        private void SyncQueryButton_Click(object sender, RoutedEventArgs e)
        {
            var query = QueryTextBox.Text;
            if (!string.IsNullOrWhiteSpace(query))
            {
                AppLogger.LogInfo($"Sync query requested from panel: {Path.GetFileName(_filePath)}");
                SyncQueryRequested?.Invoke(this, query);
                StatusTextBlock.Text = "Query synced to all panels.";
            }
        }

        private void SaveQueryButton_Click(object sender, RoutedEventArgs e)
        {
            var queryName = QueryNameTextBox.Text?.Trim();
            var query = QueryTextBox.Text?.Trim();

            if (string.IsNullOrWhiteSpace(queryName))
            {
                MessageBox.Show(
                    "Please enter a name for the query.",
                    "Query Name Required",
                    MessageBoxButton.OK,
                    MessageBoxImage.Warning);
                QueryNameTextBox.Focus();
                return;
            }

            if (string.IsNullOrWhiteSpace(query))
            {
                MessageBox.Show(
                    "Please enter a query to save.",
                    "Query Required",
                    MessageBoxButton.OK,
                    MessageBoxImage.Warning);
                QueryTextBox.Focus();
                return;
            }

            // Check if query with this name already exists
            if (SavedQueryManager.QueryExists(queryName))
            {
                var result = MessageBox.Show(
                    $"A query named '{queryName}' already exists.\n\nDo you want to overwrite it?",
                    "Confirm Overwrite",
                    MessageBoxButton.YesNo,
                    MessageBoxImage.Question);

                if (result != MessageBoxResult.Yes)
                {
                    return;
                }
            }

            try
            {
                SavedQueryManager.SaveQuery(queryName, query);
                StatusTextBlock.Text = $"Query '{queryName}' saved successfully.";
            }
            catch (Exception ex)
            {
                AppLogger.LogException(ex, "SaveQueryButton_Click");
                MessageBox.Show(
                    $"Failed to save query:\n\n{ex.Message}",
                    "Save Error",
                    MessageBoxButton.OK,
                    MessageBoxImage.Error);
            }
        }

        private void OpenQueryButton_Click(object sender, RoutedEventArgs e)
        {
            var openQueryWindow = new OpenQueryWindow
            {
                Owner = Window.GetWindow(this)
            };

            if (openQueryWindow.ShowDialog() == true && openQueryWindow.SelectedQuery != null)
            {
                QueryTextBox.Text = openQueryWindow.SelectedQuery;
                QueryNameTextBox.Text = openQueryWindow.SelectedQueryName ?? string.Empty;
                StatusTextBlock.Text = $"Query '{openQueryWindow.SelectedQueryName}' loaded.";
            }
        }

        private async void ExecuteButton_Click(object sender, RoutedEventArgs e)
        {
            await ExecuteQueryAsync();
        }

        private async Task ExecuteQueryAsync()
        {
            var query = QueryTextBox.Text?.Trim();
            
            if (string.IsNullOrEmpty(query))
            {
                StatusTextBlock.Text = "Please enter a query.";
                return;
            }

            ExecuteButton.IsEnabled = false;
            StatusTextBlock.Text = "Executing query...";
            ResultsDataGrid.ItemsSource = null;

            AppLogger.LogInfo($"Executing query on file: {_filePath}");
            AppLogger.LogDebug($"Query: {query}");

            try
            {
                var startTime = DateTime.Now;
                var dataTable = await Task.Run(() => ExecuteQuery(query));
                var elapsed = DateTime.Now - startTime;

                ResultsDataGrid.ItemsSource = dataTable.DefaultView;
                var statusMsg = $"Query completed in {elapsed.TotalMilliseconds:N0}ms. {dataTable.Rows.Count:N0} rows returned.";
                StatusTextBlock.Text = statusMsg;
                AppLogger.LogInfo(statusMsg);
            }
            catch (Exception ex)
            {
                AppLogger.LogException(ex, "ExecuteQueryAsync");
                
                StatusTextBlock.Text = $"Error: {ex.Message}";
                MessageBox.Show(
                    $"Query execution failed:\n\n{ex.Message}\n\nFull details logged to:\n{AppLogger.GetLogFilePath()}",
                    "Query Error",
                    MessageBoxButton.OK,
                    MessageBoxImage.Error);
            }
            finally
            {
                ExecuteButton.IsEnabled = true;
            }
        }

        private DataTable ExecuteQuery(string query)
        {
            var escapedPath = _filePath.Replace("'", "''").Replace("\\", "/");
            
            // Wrap the query to use the parquet file as a CTE named 'data'
            var fullQuery = $@"
                WITH {_tableAlias} AS (
                    SELECT * FROM read_parquet('{escapedPath}')
                )
                {query}";

            AppLogger.LogDebug($"Full query: {fullQuery}");
            AppLogger.LogDebug("Creating DuckDB connection...");

            using var connection = new DuckDBConnection("Data Source=:memory:");
            
            AppLogger.LogDebug("Opening connection...");
            connection.Open();

            using var command = connection.CreateCommand();
            command.CommandText = fullQuery;

            AppLogger.LogDebug("Executing command...");
            
            var dataTable = new DataTable();
            
            using var reader = command.ExecuteReader();
            
            AppLogger.LogDebug($"Reader field count: {reader.FieldCount}");
            
            // Build columns from the result schema
            for (int i = 0; i < reader.FieldCount; i++)
            {
                var columnName = reader.GetName(i);
                var columnType = reader.GetFieldType(i) ?? typeof(string);
                
                AppLogger.LogDebug($"Column {i}: {columnName} ({columnType.Name})");
                
                // Handle nullable types for display
                if (Nullable.GetUnderlyingType(columnType) != null)
                {
                    columnType = Nullable.GetUnderlyingType(columnType)!;
                }
                
                dataTable.Columns.Add(columnName, columnType);
            }

            // Read all rows
            int rowCount = 0;
            while (reader.Read())
            {
                var row = dataTable.NewRow();
                
                for (int i = 0; i < reader.FieldCount; i++)
                {
                    var value = reader.GetValue(i);
                    row[i] = value ?? DBNull.Value;
                }
                
                dataTable.Rows.Add(row);
                rowCount++;
            }

            AppLogger.LogDebug($"Read {rowCount} rows");
            return dataTable;
        }
    }
}
