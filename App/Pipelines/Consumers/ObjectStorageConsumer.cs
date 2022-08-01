using Google.Cloud.Storage.V1;
using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using System.Linq;

namespace App.Pipelines.Consumers
{
    internal class ObjectStorageConsumer : IPlayerActionConsumer
    {
        private StorageClient _storage;

        public ObjectStorageConsumer()
        {
            var builder = new StorageClientBuilder
            {
                CredentialsPath = @"C:\Users\Mrm\Downloads\eqlogalytics-298deb9992e8.json"
            };

            _storage = builder.Build();
        }

        public void ConsumeBatch(IEnumerable<string> lines)
        {
            var rows = from row in lines
                       where row != null
                       select row;

            var content = string.Join('\n', rows.ToArray());

            string bucketName = "eqlogs";
            string objectName = $"EqEvents-{DateTime.Now.ToFileTime()}.json";

            byte[] byteArray = Encoding.UTF8.GetBytes(content);
            MemoryStream stream = new MemoryStream(byteArray);
            _storage.UploadObject(bucketName, objectName, "application/octet-stream", stream);
        }
    }
}
