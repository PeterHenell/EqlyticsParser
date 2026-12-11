using System;
using System.Collections.Generic;
using System.Text;

namespace App.Pipelines.MiddleLayer
{
    internal interface IAFKConsumer
    {
        void Publish(string key, int value);
    }
}
