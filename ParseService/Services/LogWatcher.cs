//using System;
//using System.Collections.Generic;
//using System.IO;
//using System.Text;
//using System.Threading;
//using System.Threading.Tasks;

//namespace Services
//{
//    public class LogWatcher
//    {
//        private List<ParserBase> Callbacks;

//        public LogWatcher()
//        {
//            Callbacks = new List<ParserBase>();
//        }

//        public void RegisterParserCallbacks(IList<ParserBase> callbacks)
//        {
//            foreach(var c in callbacks)
//            this.Callbacks.Add(c);
//        }

//        public void Watch(string logfilepath)
//        {
//            var listeners = new List<Listener>();
//            foreach (var cv in Callbacks)
//            {
//                var listener = new Listener(cv);
//                listener.Listen();
//                listeners.Add(listener);
//            }
//            foreach (var line in WatchLogfile(logfilepath))
//            {
//                // Parallel.ForEach(listeners, listener => listener.Enqueue(line));
//                foreach(var listener in listeners)
//                    listener.Enqueue(line);
//            }
//        }

//        private IEnumerable<string> WatchLogfile(string logFilePath)
//        {
//            Console.WriteLine($"Watching {logFilePath}");
//            using (var wh = new AutoResetEvent(false))
//            {
//                var fsw = new FileSystemWatcher(".");
//                fsw.Filter = logFilePath;
//                fsw.Changed += (s, e) => wh.Set();
//                fsw.EnableRaisingEvents = true;
                
//                using (var fs = new FileStream(logFilePath, FileMode.Open, FileAccess.Read, FileShare.ReadWrite))
//                using (var bfs = new BufferedStream(fs))
//                using (var sr = new StreamReader(bfs))
//                {
//                    while(!sr.EndOfStream)
//                        sr.ReadLine();
//                    Console.WriteLine("At end of file. Watching now");
//                    string s = null;
//                    while (true)
//                    {
//                        // while (!sr.EndOfStream)
//                        // {
//                        s = sr.ReadLine();
//                        // logic för att läsa mer, så vi inte går in i wait efter varje rad
//                        if (s != null)
//                            yield return s;
//                        else
//                            wh.WaitOne(1000);

//                    }
//                }
//            }
//        }
//    }
//}
