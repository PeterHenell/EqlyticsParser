using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Threading;

namespace App.Pipelines.Producers
{
    internal class EqLogStreamSource : ILogSource
    {
        private readonly string logFilePath;

        public EqLogStreamSource(string logFilePath)
        {
            this.logFilePath = logFilePath;
        }

        public IEnumerable<string> Read(bool ignore = false)
        {
            using (var wh = new AutoResetEvent(false))
            {
                var fsw = new FileSystemWatcher(@"C:\Games\EverQuest\Logs", "eqlog_Anamorf_aradune.txt");
                //fsw.Filter = logFilePath;
                fsw.Changed += (s, e) => wh.Set();
                fsw.EnableRaisingEvents = true;

                using (var fs = new FileStream(logFilePath, FileMode.Open, FileAccess.Read, FileShare.ReadWrite))
                using (var bfs = new BufferedStream(fs))
                using (var sr = new StreamReader(bfs))
                {
                    while (!sr.EndOfStream)
                        sr.ReadLine();
                    
                    string s = null;
                    while (true)
                    {
                        s = sr.ReadLine();
                        // logic för att läsa mer, så vi inte går in i wait efter varje rad
                        if (s != null)
                            yield return s;
                        else
                            wh.WaitOne(1000);
                    }
                }
            }
        }
    }
}
