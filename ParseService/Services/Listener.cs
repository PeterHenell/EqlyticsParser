//using System;
//using System.Collections.Concurrent;
//using System.Collections.Generic;
//using System.Text.RegularExpressions;
//using System.Threading;
//using System.Threading.Tasks;
//using System.Linq;

//namespace Services
//{
//    public class Listener
//    {
//        private readonly BlockingCollection<string> _messageQueue = new BlockingCollection<string>();
//        private ParserBase service;

//        public Listener(ParserBase service)
//        {
//            this.service = service;
//        }

//        internal void Listen()
//        {

//            var thread = new Thread(ProcessQueue)
//            {
//                // This is important as it allows the process to exit while this thread is running
//                IsBackground = true
//            };
//            thread.Start();

//        }

//        public void Enqueue(string message)
//        {
//            _messageQueue.Add(message);
//        }

//        private void ProcessQueue()
//        {
//            service.Parse(_messageQueue.GetConsumingEnumerable());
//            // foreach (var item in _messageQueue.GetConsumingEnumerable())
//            // {
//            //     service.Parse(item);
//            // }
//        }

        
//    }
//}