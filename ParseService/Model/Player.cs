using System;

namespace Model
{
    public class Player
    {
        public string Name { get; set; }
        // public int Level { get; set; }
        // public string Class { get; set; }

        public static Player Parse(string entry)
        {
            var arr = entry.Split('\t');
            var player = new Player
            {
                // Group = arr[0],
                Name = arr[1],
                // Level = int.Parse(arr[2]),
                // Class = arr[3]
            };
            return player;
        }

        internal static Player Get(string v)
        {
            throw new NotImplementedException();
        }
    }
}