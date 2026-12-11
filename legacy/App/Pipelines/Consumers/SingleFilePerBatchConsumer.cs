using App.Pipelines.Transformers;
using ParseService.Model;
using System;
using System.Collections.Generic;
using System.IO;
using System.Threading;

namespace App.Pipelines.Consumers
{
    public class SingleFilePerBatchConsumer : IPlayerActionConsumer
    {
        public SingleFilePerBatchConsumer(string outputFolder)
        {
            Directory.CreateDirectory(outputFolder);
            Console.WriteLine($"outputing to {outputFolder}");
            this._outputFolder = outputFolder;
        }

        private readonly object _outputLock = new();
        private readonly string _outputFolder;
        private static int i = 0;

        public event Action<int>? OnBatchConsumed;

        public void ConsumeBatch(IEnumerable<PlayerAction> lines)
        {
            lock (_outputLock)
            {
                var filenumber = Interlocked.Increment(ref i);
                string outputFilePath = Path.Combine(_outputFolder, $"ParsedLogEvents-{filenumber}-" + DateTime.Now.ToString("yyyy-dd-MM--HH-mm-ss") + ".json");
                
                int count = 0;
                using (Stream stream = new FileStream(outputFilePath, FileMode.CreateNew))
                using (StreamWriter writer = new(stream))
                {
                    foreach (var line in lines)
                    {
                        if (line != null)
                        {
                            writer.WriteLine(JsonTransformer.Transform(line));
                            count++;
                        }
                    }
                }
                
                OnBatchConsumed?.Invoke(count);
            }
        }
    }
}