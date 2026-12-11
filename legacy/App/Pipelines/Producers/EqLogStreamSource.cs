using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Threading;
using System.Threading.Tasks;

namespace App.Pipelines.Producers
{
    public class EqLogStreamSource : ILogSource
    {
        private readonly string logFileName;
        private readonly string logDirectory;

        public EqLogStreamSource(string logDirectory, string logFileName)
        {
            this.logFileName = logFileName;
            this.logDirectory = logDirectory;
        }

        public IEnumerable<string> Read(CancellationToken cancellationToken)
        {
            using (var wh = new AutoResetEvent(false))
            using (var fsw = new FileSystemWatcher(logDirectory, logFileName))
            {
                fsw.Changed += (s, e) => 
                {
                    try { wh.Set(); } 
                    catch (ObjectDisposedException) { /* Ignore - shutting down */ }
                };
                fsw.EnableRaisingEvents = true;

                using (var fs = new FileStream(Path.Combine(logDirectory, logFileName), FileMode.Open, FileAccess.Read, FileShare.ReadWrite))
                using (var bfs = new BufferedStream(fs))
                using (var sr = new StreamReader(bfs))
                {
                    fs.Seek(0, SeekOrigin.End);
                    string s = null;
                    while (!cancellationToken.IsCancellationRequested)
                    {
                        s = sr.ReadLine();
                        if (s != null)
                            yield return s;
                        else
                            wh.WaitOne(100);
                    }
                }
                
                fsw.EnableRaisingEvents = false; // Disable before wh is disposed
            }
        }
    }
}
