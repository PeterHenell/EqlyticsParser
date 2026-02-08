using System.Collections.Generic;
using System.Windows;
using System.Windows.Controls;

namespace Frontend.Analytics
{
    /// <summary>
    /// Modal window for opening saved queries.
    /// </summary>
    public partial class OpenQueryWindow : Window
    {
        private Dictionary<string, string> _queries;

        /// <summary>
        /// Gets the selected query text after the dialog closes with OK.
        /// </summary>
        public string? SelectedQuery { get; private set; }

        /// <summary>
        /// Gets the selected query name after the dialog closes with OK.
        /// </summary>
        public string? SelectedQueryName { get; private set; }

        public OpenQueryWindow()
        {
            InitializeComponent();
            LoadQueries();
        }

        private void LoadQueries()
        {
            _queries = SavedQueryManager.GetAllQueries();
            QueryListBox.Items.Clear();

            foreach (var queryName in _queries.Keys)
            {
                QueryListBox.Items.Add(queryName);
            }

            if (QueryListBox.Items.Count == 0)
            {
                QueryPreviewTextBox.Text = "(No saved queries)";
            }
        }

        private void QueryListBox_SelectionChanged(object sender, SelectionChangedEventArgs e)
        {
            var selectedName = QueryListBox.SelectedItem as string;
            
            if (selectedName != null && _queries.TryGetValue(selectedName, out var query))
            {
                QueryPreviewTextBox.Text = query;
                LoadButton.IsEnabled = true;
                DeleteButton.IsEnabled = true;
            }
            else
            {
                QueryPreviewTextBox.Text = string.Empty;
                LoadButton.IsEnabled = false;
                DeleteButton.IsEnabled = false;
            }
        }

        private void LoadButton_Click(object sender, RoutedEventArgs e)
        {
            var selectedName = QueryListBox.SelectedItem as string;
            
            if (selectedName != null && _queries.TryGetValue(selectedName, out var query))
            {
                SelectedQueryName = selectedName;
                SelectedQuery = query;
                DialogResult = true;
                Close();
            }
        }

        private void DeleteButton_Click(object sender, RoutedEventArgs e)
        {
            var selectedName = QueryListBox.SelectedItem as string;
            
            if (selectedName != null)
            {
                var result = MessageBox.Show(
                    $"Are you sure you want to delete the query '{selectedName}'?",
                    "Confirm Delete",
                    MessageBoxButton.YesNo,
                    MessageBoxImage.Warning);

                if (result == MessageBoxResult.Yes)
                {
                    if (SavedQueryManager.DeleteQuery(selectedName))
                    {
                        LoadQueries();
                        QueryPreviewTextBox.Text = string.Empty;
                    }
                    else
                    {
                        MessageBox.Show(
                            "Failed to delete the query.",
                            "Error",
                            MessageBoxButton.OK,
                            MessageBoxImage.Error);
                    }
                }
            }
        }

        private void CancelButton_Click(object sender, RoutedEventArgs e)
        {
            DialogResult = false;
            Close();
        }
    }
}
