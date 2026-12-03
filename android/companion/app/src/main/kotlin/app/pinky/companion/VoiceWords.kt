package app.pinky.companion

/**
 * What an elder said to Guide's floating controls, in Telugu, English or
 * Hindi, as the phone's speech recognizer heard it (in Telugu script or in
 * English letters): stop the task, let them do it by hand, go on, or an
 * answer to the card on the screen.
 *
 * A spoken answer is the same as the tap it stands for and nothing more:
 * a yes answers the one card it was said to (allow once, never for the
 * whole task), and what the rules refuse, such as paying, never reaches a
 * card at all.
 */
object VoiceWords {

    sealed class Answer {
        /** Stop the task now. */
        object Stop : Answer()

        /** Pause: the person taps and picks in the app by hand. */
        object Manual : Answer()

        /** Go on from the screen as it is now. */
        object Resume : Answer()

        /** Yes to the card: Allow, or Done on a handoff. */
        object Yes : Answer()

        /** No to the card: Deny, or "None of these" on a choice. */
        object No : Answer()

        /** The card's option at this index. */
        data class Pick(val index: Int) : Answer()

        /** Words the controls do not know: what the person wants the task to do. */
        data class Other(val text: String) : Answer()

        /** Nothing heard, or an answer that fits more than one option. */
        object Unclear : Answer()
    }

    /** What the card on the screen asks, so the words are read for it. */
    enum class Card { NONE, CHOICE, APPROVAL, HANDOFF }

    private val TELUGU = 'ఀ'..'౿'

    /** latin spells Telugu script in English letters ("ఆపు" is "aapu") and leaves the rest. */
    fun latin(text: String): String {
        val out = StringBuilder()
        var i = 0
        while (i < text.length) {
            val c = text[i]
            val cons = CONSONANTS[c]
            when {
                cons != null -> {
                    val next = text.getOrNull(i + 1)
                    out.append(cons)
                    when {
                        next == VIRAMA -> i++
                        next != null && next in SIGNS -> {
                            out.append(SIGNS.getValue(next))
                            i++
                        }
                        else -> out.append('a')
                    }
                }
                c in VOWELS -> out.append(VOWELS.getValue(c))
                c == ANUSVARA -> {
                    // ం sounds as n before most consonants ("మంచ్": manch), m otherwise.
                    val next = CONSONANTS[text.getOrNull(i + 1) ?: ' ']
                    out.append(if (next != null && next[0] !in "pbmv") 'n' else 'm')
                }
                c == 'ః' -> out.append('h')
                c == '‌' || c == '‍' -> {}
                c in TELUGU && c in '౦'..'౯' -> out.append('0' + (c - '౦'))
                c in TELUGU -> {}
                else -> out.append(c)
            }
            i++
        }
        return out.toString()
    }

    private const val VIRAMA = '్'
    private const val ANUSVARA = 'ం'
    private val VOWELS = mapOf(
        'అ' to "a", 'ఆ' to "aa", 'ఇ' to "i", 'ఈ' to "ii", 'ఉ' to "u", 'ఊ' to "uu", 'ఋ' to "ru",
        'ఎ' to "e", 'ఏ' to "ee", 'ఐ' to "ai", 'ఒ' to "o", 'ఓ' to "oo", 'ఔ' to "au",
    )
    private val SIGNS = mapOf(
        'ా' to "aa", 'ి' to "i", 'ీ' to "ii", 'ు' to "u", 'ూ' to "uu", 'ృ' to "ru",
        'ె' to "e", 'ే' to "ee", 'ై' to "ai", 'ొ' to "o", 'ో' to "oo", 'ౌ' to "au",
    )
    private val CONSONANTS = mapOf(
        'క' to "k", 'ఖ' to "kh", 'గ' to "g", 'ఘ' to "gh", 'ఙ' to "n",
        'చ' to "ch", 'ఛ' to "chh", 'జ' to "j", 'ఝ' to "jh", 'ఞ' to "n",
        'ట' to "t", 'ఠ' to "th", 'డ' to "d", 'ఢ' to "dh", 'ణ' to "n",
        'త' to "t", 'థ' to "th", 'ద' to "d", 'ధ' to "dh", 'న' to "n",
        'ప' to "p", 'ఫ' to "ph", 'బ' to "b", 'భ' to "bh", 'మ' to "m",
        'య' to "y", 'ర' to "r", 'ఱ' to "r", 'ల' to "l", 'ళ' to "l", 'వ' to "v",
        'శ' to "sh", 'ష' to "sh", 'స' to "s", 'హ' to "h",
    )

    private val STOP_TOKENS = setOf("stop", "agu", "agandi", "apu", "apandi", "apey", "apeyi", "apeyandi", "apesey", "apeseyi", "ruko", "rukiye", "halt")
    private val NO_TOKENS = setOf("no", "vadu", "vaddu", "vadhu", "vaddhu", "vaddandi", "kadu", "nahi", "nahin", "none", "deny")
    private val UNITS = setOf("g", "gm", "gms", "kg", "ml", "l", "ltr", "pc", "pcs", "pack", "min", "mins", "rs", "of", "and", "x")

    // Words are compared in English letters (latin), vowels shortened:
    // "aagu", "ఆగు" and "agu" are the same word.
    private val STOP = words("stop", "stop it", "stop stop", "aagu", "aagandi", "aapu", "aapandi", "aapey", "aapeyi", "aapeyandi", "aapesey", "aapeseyi", "ruko", "rukiye", "bas", "band karo", "cancel task", "halt")
    private val MANUAL = words(
        "nenu chestanu", "nene chestanu", "nenu chesukuntanu", "nene chesukuntanu", "nenu chusukuntanu",
        "i will do it", "ill do it", "i will do it myself", "ill do it myself", "let me do it", "myself", "manual",
        "main karunga", "khud karunga", "khud karungi", "main karungi",
    )
    private val RESUME = words("resume", "continue", "go on", "carry on", "kaanivvu", "kanivvu", "konasaginchu", "malli modalupettu", "malli cheyyi", "nuvvu cheyyi", "nuvve cheyyi", "you do it", "aage karo", "chalo")
    private val YES = words("yes", "yeah", "yes please", "ok", "okay", "allow", "confirm", "book it", "do it", "avunu", "aunu", "sare", "sari", "cheyyi", "chey", "book cheyyi", "haan", "ha", "ji haan", "theek hai", "thik hai")
    private val NO = words(
        "no", "nope", "deny", "dont", "do not", "cancel", "none", "none of these", "nothing", "neither",
        "vaddu", "vaddhu", "vaddandi", "edi vaddu", "edhi vaddu", "emi vaddu", "emee vaddu", "kaadu", "kadu", "ivi vaddu",
        "nahi", "nahin", "mat karo", "koi nahi",
    )
    private val DONE = words("done", "finished", "ayipoyindi", "aipoyindi", "ayindi", "aindi", "chesanu", "ho gaya")

    // Ordinal words: "rendodi" (the second one), "number 2", "second".
    private val ORDINALS: List<Set<String>> = listOf(
        setOf("1", "1st", "one", "first", "okati", "okkati", "okkatodi", "okatodi", "modati", "modatidi", "modhatidi", "modatidhi", "mondodi", "modhati", "pehla", "pahla", "pehli"),
        setOf("2", "2nd", "two", "second", "rendu", "rendo", "rendodi", "rendodhi", "rendavadi", "rendovadi", "rendavadhi", "dusra", "dosra", "dusri"),
        setOf("3", "3rd", "three", "third", "mudu", "modu", "mudodi", "mododi", "mudavadi", "modavadi", "mudovadi", "tisra", "tesra", "tisri"),
        setOf("4", "4th", "four", "fourth", "nalugu", "nalgu", "nalugodi", "nalgodi", "nalugavadi", "naluguvadi", "chautha", "chotha", "chauthi"),
        setOf("5", "5th", "five", "fifth", "aidu", "ayidu", "aidodi", "ayidodi", "aidavadi", "panchva", "panchvi"),
        setOf("6", "6th", "six", "sixth", "aru", "arodi", "aravadi", "chhata", "chata", "chhathi"),
    ).map { set -> set.map(::short).toSet() }
    private val FILLER = words(
        "number", "option", "the", "a", "it", "please", "di", "adi", "idi", "andi", "ga", "ki", "na", "naa", "nenu", "kavali", "kaavaali",
        "one", "teesko", "teesuko", "teeskondi", "pick", "choose", "take", "want", "book", "cheyyi", "order", "le", "lo", "wala", "vala", "vali",
    )

    /** What heard means on the controls, given the card the screen shows (and its options). */
    fun answer(heard: String, card: Card = Card.NONE, options: List<String> = emptyList()): Answer {
        val said = phrase(heard)
        if (said.isEmpty()) return Answer.Unclear
        val tokens = said.split(' ')
        // Short and to the point: "aagu", "stop it", "please stop".
        if (tokens.size <= 4 && tokens.any { it in STOP_TOKENS } || said in STOP) return Answer.Stop
        if (said in MANUAL || MANUAL.any { it.contains(' ') && said.contains(it) }) return Answer.Manual
        when (card) {
            Card.CHOICE -> {
                pick(said, options)?.let { return Answer.Pick(it) }
                if (said in NO || tokens.size <= 3 && tokens.any { it in NO_TOKENS }) return Answer.No
            }
            Card.APPROVAL -> {
                if (said in NO || tokens.size <= 3 && tokens.any { it in NO_TOKENS }) return Answer.No
                if (said in YES) return Answer.Yes
            }
            Card.HANDOFF -> {
                if (said in DONE || said in YES || said in RESUME) return Answer.Yes
                if (said in NO) return Answer.No
            }
            Card.NONE -> if (said in RESUME) return Answer.Resume
        }
        return if (card == Card.NONE) Answer.Other(heard.trim()) else Answer.Unclear
    }

    /** Whether heard asks to stop: "aagu", "ఆపు", "stop". */
    fun isStop(heard: String): Boolean = answer(heard) == Answer.Stop

    /**
     * The option heard names: by what it is ("Munch", "మంచ్", "Snickers")
     * or by its place ("rendodi", "the second one", "number 2"). Null when
     * nothing fits or more than one option fits as well.
     */
    fun pick(heard: String, options: List<String>): Int? {
        val said = phrase(heard)
        if (said.isEmpty() || options.isEmpty()) return null
        val tokens = said.split(' ').filter { it.isNotEmpty() }
        byName(tokens, options)?.let { return it }
        // By place, when the words say nothing but the place.
        val rest = tokens.filter { it !in FILLER }.let { r -> if (r.size > 1) r - "one" else r.ifEmpty { tokens.filter { it == "one" } } }
        if (rest.size == 1) {
            val i = ORDINALS.indexOfFirst { rest[0] in it }
            if (i in options.indices) return i
        }
        return null
    }

    private fun byName(tokens: List<String>, options: List<String>): Int? {
        // The heard words and each pair run together ("kit kat" is "kitkat").
        val heard = (tokens + tokens.zipWithNext { a, b -> a + b })
            .filter { it !in FILLER }
            .map(::key).filter { it.length >= 2 }
        if (heard.isEmpty()) return null
        val scores = options.map { o ->
            names(o).count { name -> heard.any { close(it, name) } }
        }
        val best = scores.maxOrNull() ?: 0
        if (best == 0 || scores.count { it == best } > 1) return null
        return scores.indexOf(best)
    }

    // names are an option's words that tell it apart: not its price,
    // size, count or time.
    private fun names(option: String): List<String> =
        phrase(option).split(' ')
            .filter { w -> w.isNotEmpty() && w.none(Char::isDigit) && w !in UNITS }
            .map(::key).filter { it.length >= 2 }.distinct()

    private fun close(a: String, b: String): Boolean {
        val allowed = when {
            minOf(a.length, b.length) <= 3 -> 0
            minOf(a.length, b.length) <= 6 -> 1
            else -> 2
        }
        return distance(a, b) <= allowed
    }

    private fun distance(a: String, b: String): Int {
        var prev = IntArray(b.length + 1) { it }
        for (i in 1..a.length) {
            val cur = IntArray(b.length + 1)
            cur[0] = i
            for (j in 1..b.length) {
                val sub = if (a[i - 1] == b[j - 1]) 0 else 1
                cur[j] = minOf(prev[j] + 1, cur[j - 1] + 1, prev[j - 1] + sub)
            }
            prev = cur
        }
        return prev[b.length]
    }

    /**
     * key is a word's sound in a few letters, so that English spelling and
     * Telugu script written in English letters meet: "snickers" and
     * "స్నికర్స్" are both "snkrs", "munch" and "మంచ్" both "mnč".
     */
    fun key(word: String): String {
        var s = word.lowercase().replace("ch", "č").replace("ph", "f").replace("ck", "k").replace("q", "k")
            .replace("x", "ks").replace("w", "v").replace("z", "j")
        s = buildString {
            for ((i, c) in s.withIndex()) {
                if (c == 'c') append(if (i + 1 < s.length && s[i + 1] in "eiy") 's' else 'k') else append(c)
            }
        }
        s = s.replace("h", "")
        if (s.isEmpty()) return s
        val out = StringBuilder().append(s[0])
        for (c in s.drop(1)) {
            if (c in "aeiouy") continue
            if (out.last() != c) out.append(c)
        }
        return out.toString()
    }

    /** heard in lower-case English letters and single spaces, Telugu script spelled out, vowels shortened. */
    fun phrase(heard: String): String =
        latin(heard).lowercase()
            .replace(Regex("[’'`]"), "")
            .replace(Regex("[^a-z0-9 ]+"), " ")
            .trim().split(Regex("\\s+")).filter { it.isNotEmpty() }
            .joinToString(" ") { short(it) }

    // short shortens long vowels: "aagu" is "agu", "moodu" is "modu".
    private fun short(w: String): String = w.replace(Regex("([aeiou])\\1+"), "$1")

    private fun words(vararg w: String): Set<String> = w.map { phrase(it) }.toSet()

}
