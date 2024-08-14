using Google.Cloud.Storage.V1;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Threading;
using System.Threading.Tasks;

namespace App.Pipelines.Producers
{
    internal class GcpLogStreamSource : ILogSource
    {
        private readonly string bucketName;
        private readonly string objectName;
        private readonly StorageClient storageClient;

        public GcpLogStreamSource(string bucketName, string objectName)
        {
            this.bucketName = bucketName;
            this.objectName = objectName;
            this.storageClient = StorageClient.Create();
        }

        public async IAsyncEnumerable<string> Read(bool ignore = false)
        {
            await Task.Yield();

            using (var wh = new AutoResetEvent(false))
            {
                var memoryStream = new MemoryStream();
                await storageClient.DownloadObjectAsync(bucketName, objectName, memoryStream);
                memoryStream.Seek(0, SeekOrigin.Begin);

                using (var sr = new StreamReader(memoryStream, Encoding.UTF8))
                {
                    string line;
                    while ((line = await sr.ReadLineAsync()) != null)
                    {
                        yield return line;
                    }
                }
            }
        }
    }
}