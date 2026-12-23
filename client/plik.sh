#!/bin/bash

#
## Plik - Simple bash uploading script
#

set -e


function usage() {
    cat <<EOF
Usage: plik [options] FILE [FILE...]

A lightweight bash client for Plik file sharing.

Options:
  -u URL            Server URL (default: http://127.0.0.1:8080)
  -T TOKEN          Authentication token
  -o                OneShot (files deleted after first download)
  -r                Removable (files can be deleted by anyone)
  -S                Stream (block until someone downloads)
  -t TTL            Time to live: <N>m|h|d or seconds (default: server default)
  -e                Extend TTL on each download
  -c COMMENT        Set upload comment (markdown supported)
  -L PASSWORD       Protect upload with a password (or LOGIN:PASSWORD)
  -a                Archive all files as tar.gz
  -s                Encrypt with auto-generated passphrase (openssl)
  -p PASSPHRASE     Encrypt with given passphrase (openssl)
  -q                Quiet mode (output URLs only)
  -d                Debug mode (verbose curl output)
  -k                Insecure mode (skip TLS certificate verification)
  -v                Show server version
  -h, --help        Show this help
EOF
}

#
## Funcs
#
green='\e[0;32m'
endColor='\e[0m'
function jsonValue() {
    sed -n "s/.*\"$1\"[[:space:]]*:[[:space:]]*\"\{0,1\}\([^,\"]*\)\"\{0,1\}.*/\1/p" | head -1
}

function qecho(){
    if [ "$QUIET" == false ]; then echo "$@"; fi
}
function setTtl() {
    # $(( )) runs the commands of its value
    if [[ ! "$1" =~ ^-?[0-9]+[mhd]?$ ]]; then
        echo "Invalid TTL $1" >&2
        exit 1
    fi
    unit="${1: -1}"
    value="${1%?}"
    case "$unit" in
        "m") TTL=$(( value * 60 ));;
        "h") TTL=$(( value * 3600 ));;
        "d") TTL=$(( value * 86400 ));;
        *)   TTL=$1;;
    esac
    return
}

function urlencode() {
    local LC_ALL=C # one byte at a time
    local string="$1"
    local length=${#string}
    local encoded=""
    local c hex

    for (( i=0 ; i<length ; i++ )); do
        c=${string:$i:1}
        case "$c" in
            [a-zA-Z0-9.~_\-/:]) encoded+="$c" ;;
            *) printf -v hex '%d' "'$c"
               printf -v hex '%%%02X' "$((hex & 255))" # the byte is negative on macOS
               encoded+="$hex" ;;
        esac
    done
    echo "$encoded"
}

# Value of a top level option of the .plikrc file, e.g. plikrcValue URL. Profiles are ignored.
function plikrcValue() {
    sed -n -e '/^[[:space:]]*\[/q' -e "s/^[[:space:]]*$1[[:space:]]*=[[:space:]]*[\"']\{0,1\}\([^\"'#[:space:]]*\).*/\1/Ip" "$PLIKRC" | head -1
}

# Quote a value for the shell command given to the user
function shellQuote() {
    local quote="'\\''"
    printf "'%s'" "${1//\'/$quote}"
}

# Quote a file name for curl -F
function curlQuote() {
    local name=${1//\\/\\\\}
    printf '"%s"' "${name//\"/\\\"}"
}

# Print $FILE, or all the files as a tar.gz
function readFile() {
    if [ "$ARCHIVE" == true ]; then
        tar --create --gzip -- "${files[@]}"
    else
        cat -- "$FILE"
    fi
}

function encrypt() {
    if [ "$SECURE" == true ]; then
        openssl aes-256-cbc -e -pass "pass:$PASSPHRASE"
    else
        cat
    fi
}

#
## Vars
#
PLIK_TOKEN=${PLIK_TOKEN-""}
QUIET=false
SECURE=false
PASSPHRASE=""
ARCHIVE=false
ONESHOT=false
REMOVABLE=false
STREAM=false
EXTEND_TTL=false
COMMENTS=""
LOGIN=""
PASSWORD=""
DEBUG=false
INSECURE=false
TTL=0
CURL_OPTS=(-s)

#
## Read ~/.plikrc file
#

PLIKRC=${PLIKRC-"$HOME/.plikrc"}
if [ ! -f "$PLIKRC" ]; then
    PLIKRC="/etc/plik/plikrc"
fi

PLIKRC_URL=""
PLIKRC_TOKEN=""
if [ -f "$PLIKRC" ]; then
    PLIKRC_URL=$(plikrcValue URL)
    PLIKRC_TOKEN=$(plikrcValue Token)
    if [ "$(plikrcValue Secure)" == true ]; then
        SECURE=true
    fi
fi

# Default URL to local instance
PLIKRC_URL=${PLIKRC_URL:-"http://127.0.0.1:8080"}

# Environment variable takes precedence over plikrc file
PLIK_URL=${PLIK_URL:-$PLIKRC_URL}

#
## Parse arguments
#

declare -a files
while [ $# -gt 0 ] ; do
    case "$1" in
        -u)                   shift ; PLIK_URL="$1"   ; shift ;;
        -T)                   shift ; PLIK_TOKEN="$1" ; PLIKRC_TOKEN="" ; shift ;;
        -o) ONESHOT=true    ; shift ;;
        -r) REMOVABLE=true  ; shift ;;
        -S) STREAM=true     ; shift ;;
        -t)                   shift ; setTtl "$1"     ; shift ;;
        -e) EXTEND_TTL=true ; shift ;;
        -c)                   shift ; COMMENTS="$1"   ; shift ;;
        -L)                   shift
            LOGIN="plik"
            PASSWORD="$1"
            if [[ "$1" == ?*:* ]]; then
                LOGIN="${1%%:*}"
                PASSWORD="${1#*:}"
            fi
            shift ;;
        -a) ARCHIVE=true    ; shift ;;
        -s) SECURE=true     ; shift ;;
        -p) SECURE=true     ; shift ; PASSPHRASE="$1" ; shift ;;
        -q) QUIET=true      ; shift ;;
        -d) DEBUG=true      ; shift ;;
        -k) INSECURE=true   ; shift ;;
        -v) curl -s "${PLIK_URL}/version" ; echo ; exit 0 ;;
        -h|--help) usage    ; exit 0 ;;
        --) shift ; files=("${files[@]}" "$@") ; break ;;
        -*) echo "bad option '$1'" >&2 ; exit 1 ;;
        *) files=("${files[@]}" "$1") ; shift ;;
    esac
done

if [ "${#files[@]}" == 0 ]; then
    echo "No files specified !" >&2
    exit 1
fi

#
## Create new upload
#

# The token of the plikrc file is only for the server of the plikrc file
if [ "$PLIK_TOKEN" == "" ] && [ "$PLIKRC_TOKEN" != "" ]; then
    if [ "$PLIK_URL" == "$PLIKRC_URL" ]; then
        PLIK_TOKEN=$PLIKRC_TOKEN
    else
        echo "Warning: the token of $PLIKRC is only sent to $PLIKRC_URL (use -T to set one)" >&2
    fi
fi

if [ "$DEBUG" == true ]; then
    CURL_OPTS=(-v)
fi

if [ "$INSECURE" == true ]; then
    CURL_OPTS+=(-k)
fi

if [ "$PLIK_TOKEN" != "" ]; then
    CURL_OPTS+=(-H "X-PlikToken: $PLIK_TOKEN")
fi

COMMENTS_JSON=""
if [ "$COMMENTS" != "" ]; then
    COMMENTS_JSON=", \"Comments\" : \"$COMMENTS\""
fi

LOGIN_JSON=""
if [ "$PASSWORD" != "" ]; then
    LOGIN_JSON=", \"Login\" : \"$LOGIN\", \"Password\" : \"$PASSWORD\""
fi

OPTIONS="{ \"OneShot\" : $ONESHOT, \"Removable\" : $REMOVABLE, \"Stream\" : $STREAM, \"Ttl\" : $TTL, \"ExtendTTL\" : $EXTEND_TTL$COMMENTS_JSON$LOGIN_JSON }"
qecho -e "Create new upload on $PLIK_URL...\n"

NEW_UPLOAD_RESP=$(curl "${CURL_OPTS[@]}" -X POST -d "$OPTIONS" "$PLIK_URL/upload")
UPLOAD_ID=$(echo "$NEW_UPLOAD_RESP" | jsonValue id)

DOWNLOAD_DOMAIN=$(echo "$NEW_UPLOAD_RESP" | jsonValue downloadDomain)
if [ "$DOWNLOAD_DOMAIN" == "" ]; then
  DOWNLOAD_DOMAIN=$PLIK_URL
fi

# Handle error
if [ "$UPLOAD_ID" == "" ]; then
    ERROR_MSG=$(echo "$NEW_UPLOAD_RESP" | jsonValue message)
    if [ "$ERROR_MSG" != "" ]; then
        echo "$ERROR_MSG" >&2
    elif [ "$NEW_UPLOAD_RESP" != "" ]; then
        echo "$NEW_UPLOAD_RESP" >&2
    fi
    exit 1
fi

UPLOAD_TOKEN=$(echo "$NEW_UPLOAD_RESP" | jsonValue uploadToken)
CURL_OPTS+=(-H "X-UploadToken: $UPLOAD_TOKEN")

qecho -e " --> ${green}$PLIK_URL/#/?id=$UPLOAD_ID${endColor}\n"

#
## Test if we have to archive
#
for file in "${files[@]}"
do
    if [ -d "$file" ]; then
        ARCHIVE=true
        break
    fi
done

if [ "$ARCHIVE" == true ]; then

    ARCHIVE_NAME="archive.tar.gz"
    if [ "${#files[@]}" == 1 ]; then
        ARCHIVE_NAME="$(basename -- "${files[0]}").tar.gz"
    fi
fi

if [ "$SECURE" == true ] && [ "$PASSPHRASE" == "" ]; then
    PASSPHRASE=$(openssl rand -hex 16)
    echo "Passphrase : $PASSPHRASE" >&2
fi


#
## Upload files
#

qecho -e "Uploading files...\n"

for FILE in "${files[@]}"
do
    if [ "$ARCHIVE" == true ]; then
        FILENAME=$ARCHIVE_NAME
    else
        FILENAME=$(basename -- "$FILE")
    fi

    if [ "$ARCHIVE" == true ] || [ "$SECURE" == true ]; then
        FORM="file=@-;filename=$(curlQuote "$FILENAME")"
        FILE_RESP=$(set -o pipefail; readFile | encrypt | curl "${CURL_OPTS[@]}" -X POST -F "$FORM" "$PLIK_URL/file/$UPLOAD_ID")
    else
        FORM="file=@$(curlQuote "$FILE");filename=$(curlQuote "$FILENAME")"
        FILE_RESP=$(curl "${CURL_OPTS[@]}" -X POST -F "$FORM" "$PLIK_URL/file/$UPLOAD_ID")
    fi
    FILE_ID=$(echo "$FILE_RESP" | jsonValue id)

    # Handle error
    if [ "$FILE_ID" == "" ]; then
        ERROR_MSG=$(echo "$FILE_RESP" | jsonValue message)
        if [ "$ERROR_MSG" != "" ]; then
            echo "$ERROR_MSG" >&2
        elif [ "$FILE_RESP" != "" ]; then
            echo "$FILE_RESP" >&2
        fi
        exit 1
    fi

    # curl sends " as %22
    FILE_NAME=${FILENAME//\"/%22}
    FILE_URL="$DOWNLOAD_DOMAIN/file/$UPLOAD_ID/$FILE_ID/$FILE_NAME"

    # Compute get command
    ENCODED_URL=$(urlencode "$FILE_URL")
    COMMAND="curl -s"
    if [ "$PASSWORD" != "" ]; then
        # curl asks for the password
        COMMAND+=" -u $(shellQuote "$LOGIN")"
    fi
    COMMAND+=" $(shellQuote "$ENCODED_URL")"

    if [ "$SECURE" == true ]; then
        COMMAND+=" | openssl aes-256-cbc -d -pass $(shellQuote "pass:$PASSPHRASE")"
    fi

    if [ "$ARCHIVE" == true ]; then
        COMMAND+=" | tar zxvf -"
    else
        COMMAND+=" > $(shellQuote "$FILE_NAME")"
    fi

    # Output
    if [ "$QUIET" == true ]; then
        echo "$ENCODED_URL"
    else
        echo "$COMMAND"
    fi

    # All the files are in the archive
    if [ "$ARCHIVE" == true ]; then
        break
    fi
done
qecho

