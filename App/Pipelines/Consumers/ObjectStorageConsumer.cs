using Google.Cloud.Storage.V1;
using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Linq;
using System.Threading;
using App.Pipelines.Transformers;
using ParseService.Model;

namespace App.Pipelines.Consumers
{
    internal class ObjectStorageConsumer : IPlayerActionConsumer
    {
        private readonly StorageClient _storage;

        public ObjectStorageConsumer()
        {
            var builder = new StorageClientBuilder
            {
                CredentialsPath = @"C:\Users\Mrm\Documents\eqlogalytics.json"
            };

            _storage = builder.Build();
        }
        static int i = 0;
        public void ConsumeBatch(IEnumerable<PlayerAction> lines)
        {
            var content = string.Join('\n', lines.Select(pa => JsonTransformer.Transform(pa)));

            string bucketName = "eqlogs";
            var fileid = Interlocked.Increment(ref i);
            string objectName = $"EqEvents-{DateTime.Now.ToFileTime()}-{fileid}.json";

            byte[] byteArray = Encoding.UTF8.GetBytes(content);
            MemoryStream stream = new MemoryStream(byteArray);
            _storage.UploadObject(bucketName, objectName, "application/octet-stream", stream);
        }
    }
}
