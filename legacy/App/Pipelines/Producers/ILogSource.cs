using System.Collections.Generic;
using System.Threading;

namespace App.Pipelines.Producers
{
    public interface ILogSource
    {
        IEnumerable<string> Read(CancellationToken cancellationToken);
    }
}