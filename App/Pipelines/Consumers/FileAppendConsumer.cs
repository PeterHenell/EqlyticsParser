using App.Pipelines.Transformers;
using ParseService.Model;
using System;
using System.Collections.Generic;
using System.IO;
using System.Text;

namespace App.Pipelines.Consumers
{
    public class FileAppendConsumer : IPlayerActionConsumer
    {
        public FileAppendConsumer(string outputFilePath)
        {
            this.outputFilePath = outputFilePath;
        }

        private object _outputLock = new object();
        private string outputFilePath;

        public void ConsumeBatch(IEnumerable<PlayerAction> lines)
        {
            lock (_outputLock)
            {
                using (Stream stream = new FileStream(outputFilePath, FileMode.OpenOrCreate))
                using (StreamWriter writer = new StreamWriter(stream))
                {
                    stream.Seek(0, SeekOrigin.End);
                    foreach (var line in lines)
                    {
                        if (line != null)
                        {
                            writer.WriteLine(JsonTransformer.Transform(line));
                        }

                    }
                }
            }
        }
    }
}
