FROM node:20-alpine
# ffprobe measures uploaded media before it reaches the shared volume.
RUN apk add --no-cache ffmpeg
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --omit=dev
COPY . .
EXPOSE 8080
CMD ["node", "src/server.js"]
